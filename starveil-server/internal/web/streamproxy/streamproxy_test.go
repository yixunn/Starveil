package streamproxy

import (
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func encodeRaw(raw string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func doProxy(t *testing.T, h http.Handler, method, target string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, ProxyURL(target), nil)
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandlerRewritesManifest(t *testing.T) {
	var gotUA, gotReferer, gotPath string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotReferer = r.Header.Get("Referer")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = io.WriteString(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:2.0,\n0000000.ts\n#EXTINF:1.0,\n0000001.ts\n")
	}))
	defer upstream.Close()

	h := New(Options{
		Allow:     NewAllowList([]string{"127.0.0.1"}, nil, time.Minute),
		Transport: &http.Transport{},
	})
	rec := doProxy(t, h, http.MethodGet, upstream.URL+"/video/abc/index.m3u8", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != ManifestContentType {
		t.Fatalf("清单 Content-Type 应为 %s，实际 %q", ManifestContentType, ct)
	}
	body := rec.Body.String()
	wantSeg := ProxyURL(upstream.URL + "/video/abc/0000000.ts")
	if !strings.Contains(body, wantSeg) {
		t.Fatalf("清单应包含改写后的分片地址 %s，实际:\n%s", wantSeg, body)
	}
	if strings.Contains(body, "\n0000000.ts") {
		t.Fatalf("清单里不应残留相对分片地址:\n%s", body)
	}
	if gotPath != "/video/abc/index.m3u8" || gotUA == "" || gotReferer != upstream.URL+"/" {
		t.Fatalf("上游请求头不符合预期: path=%q ua=%q referer=%q", gotPath, gotUA, gotReferer)
	}

	// 第二次请求命中清单缓存，不应再打上游。
	rec2 := doProxy(t, h, http.MethodGet, upstream.URL+"/video/abc/index.m3u8", nil)
	if rec2.Body.String() != body {
		t.Fatal("缓存命中的清单内容应一致")
	}
}

func TestHandlerPassesRangeAndPartialStatus(t *testing.T) {
	var gotRange, gotEncoding string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRange = r.Header.Get("Range")
		gotEncoding = r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Type", "video/mp2t")
		w.Header().Set("Content-Range", "bytes 2-5/100")
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("2345"))
	}))
	defer upstream.Close()

	h := New(Options{
		Allow:     NewAllowList([]string{"127.0.0.1"}, nil, time.Minute),
		Transport: &http.Transport{},
	})
	rec := doProxy(t, h, http.MethodGet, upstream.URL+"/seg/0000000.ts", func(r *http.Request) {
		r.Header.Set("Range", "bytes=2-5")
	})
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("期望 206，实际 %d", rec.Code)
	}
	if rec.Body.String() != "2345" {
		t.Fatalf("分片内容应透传，实际 %q", rec.Body.String())
	}
	if got := rec.Header().Get("Content-Range"); got != "bytes 2-5/100" {
		t.Fatalf("Content-Range 应透传，实际 %q", got)
	}
	if gotRange != "bytes=2-5" {
		t.Fatalf("Range 应转发给上游，实际 %q", gotRange)
	}
	if gotEncoding != "identity" {
		t.Fatalf("上游应禁用压缩，实际 Accept-Encoding=%q", gotEncoding)
	}
}

func TestHandlerRejectsUnlistedHost(t *testing.T) {
	h := New(Options{
		Allow:     NewAllowList([]string{"s3.bfllvip.com"}, nil, time.Minute),
		Transport: &http.Transport{},
	})
	rec := doProxy(t, h, http.MethodGet, "https://evil.example.com/index.m3u8", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("白名单外域名应 403，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "允许列表") {
		t.Fatalf("错误信息应可读，实际 %q", rec.Body.String())
	}
}

func TestHandlerBlocksPrivateAddresses(t *testing.T) {
	hit := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		_, _ = w.Write([]byte("internal"))
	}))
	defer upstream.Close()

	// 白名单放行 localhost/127.0.0.1，但拨号层必须拦下内网地址。
	h := New(Options{Allow: NewAllowList([]string{"127.0.0.1", "localhost"}, nil, time.Minute)})
	targets := []string{
		upstream.URL + "/secret.ts",
		strings.Replace(upstream.URL, "127.0.0.1", "localhost", 1) + "/secret.ts",
	}
	for _, target := range targets {
		rec := doProxy(t, h, http.MethodGet, target, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("内网目标应 403，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}
	if hit {
		t.Fatal("SSRF 防护失效：内网上游被访问到了")
	}
}

func TestHandlerMethodAndTokenErrors(t *testing.T) {
	h := New(Options{Allow: NewAllowList([]string{"s3.bfllvip.com"}, nil, time.Minute)})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, Path, nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("POST 应 405 并给 Allow 头，实际 %d %q", rec.Code, rec.Header().Get("Allow"))
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Path+"?u=@@@notbase64@@@", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 token 应 400，实际 %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Path+"?u="+encodeRaw("ftp://s3.bfllvip.com/a.m3u8"), nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非 http(s) 目标应 400，实际 %d", rec.Code)
	}
}

func TestHandlerManifestSingleflight(t *testing.T) {
	var hits atomic.Int32
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		<-release
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = io.WriteString(w, "#EXTM3U\n#EXTINF:1.0,\n0000000.ts\n")
	}))
	defer upstream.Close()

	h := New(Options{
		Allow:     NewAllowList([]string{"127.0.0.1"}, nil, time.Minute),
		Transport: &http.Transport{},
	})
	target := upstream.URL + "/video/abc/index.m3u8"
	const n = 8
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doProxy(t, h, http.MethodGet, target, nil)
			codes <- rec.Code
		}()
	}
	time.Sleep(100 * time.Millisecond)
	close(release)
	wg.Wait()
	close(codes)

	for code := range codes {
		if code != http.StatusOK {
			t.Fatalf("并发请求都应 200，实际 %d", code)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("同清单并发请求应只打一次源站，实际 %d 次", got)
	}
}

func TestManifestCacheServesStaleWhileRefreshing(t *testing.T) {
	var hits atomic.Int32
	refreshStarted := make(chan struct{})
	releaseRefresh := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		if hits.Add(1) == 1 {
			_, _ = io.WriteString(w, "#EXTM3U\n#EXTINF:1.0,\nold.ts\n")
			return
		}
		close(refreshStarted)
		<-releaseRefresh
		_, _ = io.WriteString(w, "#EXTM3U\n#EXTINF:1.0,\nnew.ts\n")
	}))
	defer upstream.Close()

	h := New(Options{
		Allow:       NewAllowList([]string{"127.0.0.1"}, nil, time.Minute),
		Transport:   &http.Transport{},
		ManifestTTL: 30 * time.Millisecond,
	})
	target := upstream.URL + "/video/abc/index.m3u8"
	first := doProxy(t, h, http.MethodGet, target, nil)
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), encodeSegment(upstream.URL+"/video/abc/old.ts")) {
		t.Fatalf("首次请求应返回改写后的旧清单: %d %s", first.Code, first.Body.String())
	}
	time.Sleep(60 * time.Millisecond)

	// 过期后再来：应立即返回旧清单（不等待后台刷新完成）。
	second := doProxy(t, h, http.MethodGet, target, nil)
	if !strings.Contains(second.Body.String(), encodeSegment(upstream.URL+"/video/abc/old.ts")) {
		t.Fatalf("过期条目刷新期间应继续返回旧清单: %s", second.Body.String())
	}
	select {
	case <-refreshStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("过期条目应触发后台刷新")
	}
	close(releaseRefresh)

	deadline := time.Now().Add(2 * time.Second)
	for {
		rec := doProxy(t, h, http.MethodGet, target, nil)
		if strings.Contains(rec.Body.String(), encodeSegment(upstream.URL+"/video/abc/new.ts")) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("后台刷新完成后应返回新清单: %s", rec.Body.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func encodeSegment(raw string) string {
	return ProxyURL(raw)
}

func TestHandlerConcurrencyLimit(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		_, _ = w.Write([]byte("ok"))
	}))
	defer upstream.Close()
	defer close(release)

	h := New(Options{
		Allow:         NewAllowList([]string{"127.0.0.1"}, nil, time.Minute),
		Transport:     &http.Transport{},
		MaxConcurrent: 1,
	})
	first := make(chan int, 1)
	go func() {
		req := httptest.NewRequest(http.MethodGet, ProxyURL(upstream.URL+"/a.ts"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		first <- rec.Code
	}()
	time.Sleep(100 * time.Millisecond)
	rec := doProxy(t, h, http.MethodGet, upstream.URL+"/b.ts", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("超过并发上限应 503，实际 %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("503 应带 Retry-After，实际 %q", rec.Header().Get("Retry-After"))
	}
	release <- struct{}{}
	if code := <-first; code != http.StatusOK {
		t.Fatalf("首请求应正常完成，实际 %d", code)
	}
}

func TestIsPublicIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.1.1",
		"100.64.0.1", "0.0.0.0", "255.255.255.255", "224.0.0.1", "::1", "fe80::1", "fc00::1",
		"::ffff:127.0.0.1",
	}
	for _, raw := range blocked {
		if isPublicIP(net.ParseIP(raw)) {
			t.Fatalf("%s 应被判为非公网地址", raw)
		}
	}
	for _, raw := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"} {
		if !isPublicIP(net.ParseIP(raw)) {
			t.Fatalf("%s 应被判为公网地址", raw)
		}
	}
}
