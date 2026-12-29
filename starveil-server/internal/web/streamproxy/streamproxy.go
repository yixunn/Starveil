// Package streamproxy 为 C 端 Web 播放器提供同源流代理（GET/HEAD /play-stream?u=...）。
//
// 背景：采集来的播放地址来自第三方 CDN（s3.bfllvip.com 等），响应要么不带可用的
// CORS 头、要么带 `Access-Control-Allow-Origin: *` 同时声明 `Allow-Credentials: true`
// （浏览器在带凭据模式下会拒收），hls.js 在 Chromium 里拉流直接被拦。代理以后
// 播放清单和分片都从本站域名取，浏览器不再跨域；清单里的相对/绝对地址会被改写
// 成继续走代理的地址，Range 原样透传。
//
// 安全边界：只代理片库地址里出现过的来源域名（白名单由 vod_episode 动态加载），
// 拨号层再拦截所有内网/回环/链路本地地址，防止代理被当成 SSRF 跳板。
package streamproxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Path 是代理路由路径（与 nginx / 前端约定一致）。
	Path = "/play-stream"
	// QueryParam 是承载原始播放地址（base64url，无填充）的参数名。
	QueryParam = "u"
	// ManifestContentType 是改写后清单的响应类型。
	ManifestContentType = "application/vnd.apple.mpegurl"
	// maxManifestBytes 是允许缓存在内存里改写/缓存的清单大小上限。
	maxManifestBytes = 8 << 20
	// maxTokenBytes 限制传入的 token 长度，避免有人拿超长 query 占内存。
	maxTokenBytes = 16 << 10
	// defaultMaxConcurrent 是同时向上游拉流的请求上限。
	defaultMaxConcurrent = 64
	// defaultManifestTTL 是清单在进程内的缓存秒数：片库清单是 VOD 静态文件，
	// 短缓存足以挡掉"同时起播多路"时的重复拉取，又不会让运营改源后久等。
	defaultManifestTTL = 15 * time.Second
	// manifestCacheMaxEntries 是清单缓存的条目上限。
	manifestCacheMaxEntries = 256
	// manifestFetchTimeout 是后台刷新清单的最长时间上限；
	// 发起请求的客户端断开不应打断共享拉取，否则同批等待者一起失败。
	manifestFetchTimeout = 20 * time.Second
	// streamWriteIdleTimeout 是向客户端写一块分片的最长等待：慢客户端
	// 不能无期限占着并发槽位（64 个槽位用完后全站起播都会 503）。
	streamWriteIdleTimeout = 60 * time.Second
	// upstreamUserAgent 是转发给源站的 UA：部分源站会拒绝空 UA。
	upstreamUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"
)

var errBadToken = errors.New("streamproxy: 播放地址参数无效")

var (
	errUnexpectedStatus = errors.New("streamproxy: 源站返回错误状态")
	errManifestTooLarge = errors.New("streamproxy: 源站清单过大")
	errNotManifest      = errors.New("streamproxy: 源站内容不是清单")
)

// ProxyURL 把外部播放地址编码成同源代理地址。
//
// 非 http(s) 绝对地址原样返回（例如站内地址、空串）；清单地址追加 format=m3u8，
// 让前端 isHlsUrl 能识别出这是 HLS 流并挂上 hls 插件。
func ProxyURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return raw
	}
	out := Path + "?" + QueryParam + "=" + base64.RawURLEncoding.EncodeToString([]byte(raw))
	if isManifestPath(u.Path) {
		out += "&format=m3u8"
	}
	return out
}

// decodeTarget 解码 ?u= 里的原始地址。
func decodeTarget(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > maxTokenBytes {
		return "", errBadToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", errBadToken
	}
	return string(payload), nil
}

// Options 是 Handler 的装配参数。
type Options struct {
	// Allow 是来源域名白名单；nil 表示拒绝一切请求（fail-closed）。
	Allow *AllowList
	// Transport 是上游 HTTP 客户端的传输层；为空时使用带 SSRF 拨号防护的默认实现。
	Transport http.RoundTripper
	// MaxConcurrent 是同时在途的上游请求上限；<=0 取默认值。
	MaxConcurrent int
	// ManifestTTL 是清单缓存时长；<=0 取默认值。
	ManifestTTL time.Duration
	// Logger 用于错误日志；为空时使用 slog.Default()。
	Logger *slog.Logger
}

// Handler 处理 /play-stream 请求。
type Handler struct {
	allow    *AllowList
	client   *http.Client
	sem      chan struct{}
	logger   *slog.Logger
	cache    *manifestCache
	bufPool  sync.Pool
	manifest time.Duration
}

// New 构造同源流代理。
func New(opts Options) *Handler {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	transport := opts.Transport
	if transport == nil {
		transport = newSafeTransport()
	}
	maxConc := opts.MaxConcurrent
	if maxConc <= 0 {
		maxConc = defaultMaxConcurrent
	}
	ttl := opts.ManifestTTL
	if ttl <= 0 {
		ttl = defaultManifestTTL
	}
	h := &Handler{
		allow:    opts.Allow,
		sem:      make(chan struct{}, maxConc),
		logger:   logger,
		cache:    newManifestCache(ttl, manifestCacheMaxEntries),
		manifest: ttl,
	}
	h.bufPool.New = func() any {
		buf := make([]byte, 32<<10)
		return &buf
	}
	checkRedirect := func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return errors.New("streamproxy: 重定向次数过多")
		}
		if h.allow == nil || !h.allow.Allowed(req.Context(), req.URL.Hostname()) {
			return errBlockedAddress
		}
		return nil
	}
	h.client = &http.Client{Transport: transport, CheckRedirect: checkRedirect}
	return h
}

// ServeHTTP 实现 GET/HEAD /play-stream?u=<base64url>。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		h.fail(w, r, http.StatusMethodNotAllowed, "流代理仅支持 GET/HEAD", "")
		return
	}
	target, err := decodeTarget(r.URL.Query().Get(QueryParam))
	if err != nil {
		h.fail(w, r, http.StatusBadRequest, "播放地址参数无效", "")
		return
	}
	tu, err := url.Parse(target)
	if err != nil || (tu.Scheme != "http" && tu.Scheme != "https") || tu.Host == "" || tu.User != nil {
		h.fail(w, r, http.StatusBadRequest, "播放地址格式不受支持", "")
		return
	}
	if h.allow == nil || !h.allow.Allowed(r.Context(), tu.Hostname()) {
		h.fail(w, r, http.StatusForbidden, "播放来源不在允许列表内", tu.Hostname())
		return
	}
	select {
	case h.sem <- struct{}{}:
		defer func() { <-h.sem }()
	default:
		w.Header().Set("Retry-After", "1")
		h.fail(w, r, http.StatusServiceUnavailable, "流代理繁忙，请稍后重试", tu.Hostname())
		return
	}

	start := time.Now()
	if r.Method == http.MethodGet && isManifestPath(tu.Path) && strings.TrimSpace(r.Header.Get("Range")) == "" {
		body, loadErr := h.cache.getOrLoad(r.Context(), target, func(c context.Context) ([]byte, error) {
			return h.loadManifest(c, target, tu)
		})
		if loadErr == nil {
			h.writeManifest(w, body, r.Method)
			h.logDone(r, tu, http.StatusOK, int64(len(body)), start, "manifest")
			return
		}
		// 源站异常或内容不是清单时落到下面的通用流程，保持原有状态码与透传行为。
	}

	// 长视频要连续写：清掉本次请求的写截止时间，避免服务端默认 WriteTimeout 写到一半断流。
	// 清单响应不在这里清：它是一次性小响应，慢客户端仍受默认写超时约束。
	if rc := http.NewResponseController(w); rc != nil {
		_ = rc.SetWriteDeadline(time.Time{})
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, nil)
	if err != nil {
		h.fail(w, r, http.StatusBadGateway, "代理请求构造失败", tu.Hostname())
		return
	}
	req.Header.Set("User-Agent", upstreamUserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Referer", refererOf(tu))
	if rg := strings.TrimSpace(r.Header.Get("Range")); rg != "" {
		req.Header.Set("Range", rg)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		h.failUpstream(w, r, tu, err)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		copyRelayHeaders(w.Header(), resp.Header)
		w.WriteHeader(resp.StatusCode)
		if r.Method != http.MethodHead {
			_, _ = io.CopyN(w, resp.Body, 64<<10)
		}
		h.logDone(r, tu, resp.StatusCode, 0, start, "upstream-error")
		return
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	manifestHint := isManifestPath(tu.Path) || strings.Contains(contentType, "mpegurl")
	if manifestHint && r.Method == http.MethodGet {
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
		if readErr != nil {
			h.fail(w, r, http.StatusBadGateway, "源站清单读取失败", tu.Hostname())
			return
		}
		if len(body) > maxManifestBytes {
			h.fail(w, r, http.StatusBadGateway, "源站清单过大", tu.Hostname())
			return
		}
		if bytes.HasPrefix(bytes.TrimSpace(body), []byte("#EXTM3U")) {
			rewritten := rewritePlaylist(body, tu)
			h.cache.put(target, rewritten)
			h.writeManifest(w, rewritten, r.Method)
			h.logDone(r, tu, http.StatusOK, int64(len(rewritten)), start, "manifest")
			return
		}
		// 扩展名像清单但内容不是：按普通二进制回放已读到的字节。
		copyRelayHeaders(w.Header(), resp.Header)
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
		h.logDone(r, tu, resp.StatusCode, int64(len(body)), start, "passthrough")
		return
	}

	copyRelayHeaders(w.Header(), resp.Header)
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", contentTypeByPath(tu.Path))
	}
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		h.logDone(r, tu, resp.StatusCode, 0, start, "head")
		return
	}
	bufp := h.bufPool.Get().(*[]byte)
	n, copyErr := h.relayStream(w, resp.Body, bufp)
	h.bufPool.Put(bufp)
	if copyErr != nil {
		h.logger.Warn("流代理转发中断", "host", tu.Hostname(), "err", copyErr.Error())
	}
	h.logDone(r, tu, resp.StatusCode, n, start, "stream")
}

// relayStream 把上游分片写回客户端；每写一块刷新一次写截止时间，
// 让"连接还在但长期不读"的客户端在超时后断开并释放并发槽位。
func (h *Handler) relayStream(w http.ResponseWriter, src io.Reader, buf *[]byte) (int64, error) {
	rc := http.NewResponseController(w)
	var written int64
	for {
		n, readErr := src.Read(*buf)
		if n > 0 {
			_ = rc.SetWriteDeadline(time.Now().Add(streamWriteIdleTimeout))
			wn, writeErr := w.Write((*buf)[:n])
			written += int64(wn)
			if writeErr != nil {
				return written, writeErr
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return written, nil
			}
			return written, readErr
		}
	}
}

// loadManifest 拉取并改写一份 HLS 清单；非清单内容与源站错误返回 error，
// 由调用方决定是否回落到通用代理流程。
func (h *Handler) loadManifest(ctx context.Context, target string, tu *url.URL) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", upstreamUserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Referer", refererOf(tu))

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		return nil, errUnexpectedStatus
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxManifestBytes {
		return nil, errManifestTooLarge
	}
	if !bytes.HasPrefix(bytes.TrimSpace(body), []byte("#EXTM3U")) {
		return nil, errNotManifest
	}
	return rewritePlaylist(body, tu), nil
}

func (h *Handler) writeManifest(w http.ResponseWriter, body []byte, method string) {
	hdr := w.Header()
	hdr.Set("Content-Type", ManifestContentType)
	hdr.Set("Content-Length", strconv.Itoa(len(body)))
	hdr.Set("Cache-Control", "no-cache")
	hdr.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func (h *Handler) failUpstream(w http.ResponseWriter, r *http.Request, tu *url.URL, err error) {
	switch {
	case errors.Is(err, errBlockedAddress):
		h.fail(w, r, http.StatusForbidden, "目标地址不允许访问", tu.Hostname())
	case errors.Is(err, context.Canceled) || r.Context().Err() != nil:
		// 客户端已断开，连接已经没了，不用再写响应。
	case isTimeout(err):
		h.fail(w, r, http.StatusGatewayTimeout, "源站响应超时", tu.Hostname())
	default:
		h.fail(w, r, http.StatusBadGateway, "源站不可达", tu.Hostname())
	}
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, status int, msg, host string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(msg))
	}
	attrs := []any{"status", status, "path", r.URL.Path, "msg", msg}
	if host != "" {
		attrs = append(attrs, "target_host", host)
	}
	h.logger.Warn("流代理拒绝/失败", attrs...)
}

func (h *Handler) logDone(r *http.Request, tu *url.URL, status int, bytes int64, start time.Time, kind string) {
	h.logger.Info("流代理",
		slog.String("target_host", tu.Hostname()),
		slog.String("target_path", tu.Path),
		slog.Int("status", status),
		slog.Int64("bytes", bytes),
		slog.String("kind", kind),
		slog.Int64("ms", time.Since(start).Milliseconds()),
		slog.String("request_id", requestID(r)),
	)
}

func requestID(r *http.Request) string {
	return r.Header.Get("X-Request-Id")
}

// copyRelayHeaders 只透传播放必需的响应头，其余一律不透传。
func copyRelayHeaders(dst, src http.Header) {
	for _, key := range []string{
		"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges",
		"Last-Modified", "ETag", "Cache-Control",
	} {
		if v := src.Get(key); v != "" {
			dst.Set(key, v)
		}
	}
}

func contentTypeByPath(path string) string {
	lower := strings.ToLower(path)
	switch {
	case strings.HasSuffix(lower, ".ts"):
		return "video/mp2t"
	case strings.HasSuffix(lower, ".m4s"), strings.HasSuffix(lower, ".mp4"):
		return "video/mp4"
	case strings.HasSuffix(lower, ".aac"):
		return "audio/aac"
	default:
		return "application/octet-stream"
	}
}

func refererOf(u *url.URL) string {
	return u.Scheme + "://" + u.Host + "/"
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// manifestCache 是清单改写的短时缓存：并发起播同一部影片时只打一次源站。
// 过期条目在后台刷新期间继续返回旧清单，避免播放器每次刷新都等 1-2 秒源站响应。
type manifestCache struct {
	mu           sync.Mutex
	ttl          time.Duration
	max          int
	now          func() time.Time
	fetchTimeout time.Duration
	items        map[string]manifestEntry
	flights      map[string]*manifestFlight
}

type manifestEntry struct {
	body    []byte
	expires time.Time
}

type manifestFlight struct {
	done chan struct{}
	body []byte
	err  error
}

func newManifestCache(ttl time.Duration, max int) *manifestCache {
	return &manifestCache{
		ttl:          ttl,
		max:          max,
		now:          time.Now,
		fetchTimeout: manifestFetchTimeout,
		items:        make(map[string]manifestEntry),
		flights:      make(map[string]*manifestFlight),
	}
}

// getOrLoad 返回改写后的清单：新鲜命中直接返回；过期条目先回旧值，同时后台刷新；
// 完全未命中时合并并发请求（singleflight），同批等待者只触发一次源站拉取。
func (c *manifestCache) getOrLoad(
	ctx context.Context,
	key string,
	load func(context.Context) ([]byte, error),
) ([]byte, error) {
	c.mu.Lock()
	if entry, ok := c.items[key]; ok {
		if c.now().Before(entry.expires) {
			body := entry.body
			c.mu.Unlock()
			return body, nil
		}
		if _, active := c.flights[key]; !active {
			c.startFlightLocked(key, load)
		}
		body := entry.body
		c.mu.Unlock()
		return body, nil
	}
	flight, joining := c.flights[key]
	if !joining {
		flight = c.startFlightLocked(key, load)
	}
	c.mu.Unlock()
	select {
	case <-flight.done:
		return flight.body, flight.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// startFlightLocked 启动一次后台拉取；调用方必须持有 c.mu。
func (c *manifestCache) startFlightLocked(
	key string,
	load func(context.Context) ([]byte, error),
) *manifestFlight {
	flight := &manifestFlight{done: make(chan struct{})}
	c.flights[key] = flight
	go func() {
		fetchCtx, cancel := context.WithTimeout(context.Background(), c.fetchTimeout)
		defer cancel()
		body, err := load(fetchCtx)
		c.mu.Lock()
		delete(c.flights, key)
		if err == nil {
			c.putLocked(key, body)
		}
		c.mu.Unlock()
		flight.body, flight.err = body, err
		close(flight.done)
	}()
	return flight
}

func (c *manifestCache) put(key string, body []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.putLocked(key, body)
}

func (c *manifestCache) putLocked(key string, body []byte) {
	now := c.now()
	if len(c.items) >= c.max {
		for k, e := range c.items {
			if !now.Before(e.expires) {
				delete(c.items, k)
			}
		}
	}
	for len(c.items) >= c.max {
		for k := range c.items {
			delete(c.items, k)
			break
		}
	}
	c.items[key] = manifestEntry{body: body, expires: now.Add(c.ttl)}
}
