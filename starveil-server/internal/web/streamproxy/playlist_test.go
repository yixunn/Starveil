package streamproxy

import (
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
)

func decodeProxyTarget(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("解析代理地址失败 %q: %v", raw, err)
	}
	if u.Path != Path {
		t.Fatalf("期望代理路径 %s，实际 %s", Path, u.Path)
	}
	payload, err := base64.RawURLEncoding.DecodeString(u.Query().Get(QueryParam))
	if err != nil {
		t.Fatalf("解码 token 失败 %q: %v", raw, err)
	}
	return string(payload)
}

func TestRewritePlaylistRelativeAndAbsolute(t *testing.T) {
	base, _ := url.Parse("https://s3.bfllvip.com/video/abc/index.m3u8")
	input := "#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:3.48,\n0000000.ts\n#EXTINF:4.00,\nhttps://cdn.example.com/x/1.ts\n#EXT-X-STREAM-INF:RESOLUTION=640x360\nsub/index.m3u8\n"
	out := string(rewritePlaylist([]byte(input), base))
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if lines[0] != "#EXTM3U" || lines[1] != "#EXT-X-VERSION:3" || !strings.HasPrefix(lines[2], "#EXTINF:3.48") {
		t.Fatalf("标签行应原样保留: %v", lines[:3])
	}
	if got := decodeProxyTarget(t, lines[3]); got != "https://s3.bfllvip.com/video/abc/0000000.ts" {
		t.Fatalf("相对分片应解析成源站绝对地址，得到 %s", got)
	}
	if got := decodeProxyTarget(t, lines[5]); got != "https://cdn.example.com/x/1.ts" {
		t.Fatalf("绝对分片应保持原地址，得到 %s", got)
	}
	if !strings.HasPrefix(lines[5], Path+"?u=") {
		t.Fatalf("绝对分片应改写成代理地址: %s", lines[5])
	}
	if !strings.Contains(lines[7], "format=m3u8") {
		t.Fatalf("子清单代理地址应带 format=m3u8: %s", lines[7])
	}
	if got := decodeProxyTarget(t, lines[7]); got != "https://s3.bfllvip.com/video/abc/sub/index.m3u8" {
		t.Fatalf("相对子清单应解析成源站绝对地址，得到 %s", got)
	}
}

func TestRewritePlaylistURIAttributes(t *testing.T) {
	base, _ := url.Parse("https://v.example.com/2024/index.m3u8")
	input := "#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"key.bin\",IV=0x01\n#EXT-X-MAP:URI=\"https://cdn.example.com/init.mp4\"\n#EXT-X-SESSION-DATA:DATA-ID=\"x\",URI=\"data:text/plain,hi\"\n"
	out := string(rewritePlaylist([]byte(input), base))
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if !strings.Contains(lines[1], `URI="/play-stream?u=`) {
		t.Fatalf("KEY 的 URI 应被改写: %s", lines[1])
	}
	start := strings.Index(lines[1], `URI="`) + len(`URI="`)
	end := start + strings.Index(lines[1][start:], `"`)
	if got := decodeProxyTarget(t, lines[1][start:end]); got != "https://v.example.com/2024/key.bin" {
		t.Fatalf("KEY 相对地址解析错误: %s", got)
	}
	if !strings.Contains(lines[2], `URI="/play-stream?u=`) {
		t.Fatalf("MAP 的绝对 URI 应被改写: %s", lines[2])
	}
	if !strings.Contains(lines[3], `URI="data:text/plain,hi"`) {
		t.Fatalf("非 http(s) 的 URI 应原样保留: %s", lines[3])
	}
}

func TestRewritePlaylistCRLF(t *testing.T) {
	base, _ := url.Parse("https://v.example.com/a/index.m3u8")
	out := string(rewritePlaylist([]byte("#EXTM3U\r\n#EXTINF:2,\r\nseg.ts\r\n"), base))
	if strings.Contains(out, "\r") {
		t.Fatalf("改写后不应残留 CR: %q", out)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("改写后应以换行结尾: %q", out)
	}
}

func TestProxyURLKeepsNonHTTP(t *testing.T) {
	if got := ProxyURL(""); got != "" {
		t.Fatalf("空地址应原样返回: %q", got)
	}
	if got := ProxyURL("/local/path"); got != "/local/path" {
		t.Fatalf("站内路径应原样返回: %q", got)
	}
	if got := ProxyURL("javascript:alert(1)"); got != "javascript:alert(1)" {
		t.Fatalf("非 http 地址应原样返回: %q", got)
	}
	got := ProxyURL("https://v.example.com/1.mp4")
	if !strings.HasPrefix(got, Path+"?u=") || strings.Contains(got, "format=m3u8") {
		t.Fatalf("普通视频地址不应带 format=m3u8: %q", got)
	}
}
