package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/web/streamproxy"
)

// rewritePlayURLsForWeb 把同源 Web 浏览器拿到的播放地址改写成同源流代理地址。
//
// 浏览器直接拉第三方 CDN 的 m3u8 会被 CORS 拦下（源站缺 CORS 头，或 `*` 与
// Allow-Credentials 组合被拒），所以 Web 端只认本站域名。原生 App 没有 CORS 约束，
// 继续拿直连地址：只有携带同源浏览器信号（Referer / Sec-Fetch-Site）的请求才改写。
func rewritePlayURLsForWeb(r *http.Request, info *service.PlayInfo) {
	if info == nil || !transport.IsSameOriginBrowser(r) {
		return
	}
	info.URL = streamproxy.ProxyURL(info.URL)
	for i := range info.Lines {
		info.Lines[i].URL = streamproxy.ProxyURL(info.Lines[i].URL)
	}
}
