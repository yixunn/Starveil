package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/web/streamproxy"
)

func demoPlayInfo() service.PlayInfo {
	return service.PlayInfo{
		URL: "https://s3.bfllvip.com/video/abc/index.m3u8",
		Lines: []service.PlayLine{
			{SID: 0, URL: "https://s3.bfllvip.com/video/abc/index.m3u8", Status: "ready", Current: true},
			{SID: 1, URL: "https://v.fengbao14.com/video/abc/index.m3u8", Status: "ready"},
			{SID: 2, URL: "", Status: "missing"},
		},
	}
}

func TestRewritePlayURLsForWeb(t *testing.T) {
	r := httptest.NewRequest("GET", "https://api.avafun.top/api/v1.vod/playUrl", nil)
	r.Host = "api.avafun.top"
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Referer", "https://api.avafun.top/watch/473/0/1")
	r.Header.Set("Sec-Fetch-Site", "same-origin")

	info := demoPlayInfo()
	rewritePlayURLsForWeb(r, &info)
	want := streamproxy.ProxyURL("https://s3.bfllvip.com/video/abc/index.m3u8")
	if info.URL != want {
		t.Fatalf("Web 播放地址应改写成同源代理，期望 %q，实际 %q", want, info.URL)
	}
	if !strings.HasPrefix(info.URL, "/play-stream?u=") || !strings.Contains(info.URL, "format=m3u8") {
		t.Fatalf("代理地址应带 format=m3u8 供前端识别 HLS: %q", info.URL)
	}
	if info.Lines[0].URL != want {
		t.Fatalf("换源清单里的首条地址也应改写，实际 %q", info.Lines[0].URL)
	}
	if info.Lines[1].URL != streamproxy.ProxyURL("https://v.fengbao14.com/video/abc/index.m3u8") {
		t.Fatalf("换源清单里其它线路地址也应改写，实际 %q", info.Lines[1].URL)
	}
	if info.Lines[2].URL != "" {
		t.Fatalf("空地址应保持为空，实际 %q", info.Lines[2].URL)
	}
}

func TestRewritePlayURLsSkipsNativeClients(t *testing.T) {
	r := httptest.NewRequest("GET", "https://api.avafun.top/api/v1.vod/playUrl", nil)
	r.Host = "api.avafun.top"
	info := demoPlayInfo()
	rewritePlayURLsForWeb(r, &info)
	if info.URL != "https://s3.bfllvip.com/video/abc/index.m3u8" {
		t.Fatalf("原生客户端应继续拿直连地址，实际 %q", info.URL)
	}
	if info.Lines[0].URL != "https://s3.bfllvip.com/video/abc/index.m3u8" {
		t.Fatalf("原生客户端换源地址不应改写，实际 %q", info.Lines[0].URL)
	}
}
