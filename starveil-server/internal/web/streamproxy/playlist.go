package streamproxy

import (
	"net/url"
	"regexp"
	"strings"
)

// uriAttrRe 匹配 HLS 标签里的 URI="..." 属性（EXT-X-KEY / EXT-X-MAP / EXT-X-MEDIA 等）。
var uriAttrRe = regexp.MustCompile(`URI="([^"]*)"`)

// rewritePlaylist 把 m3u8 清单里的分片 / 子清单 / 密钥地址全部改写成同源代理地址。
//
// 规则：
//   - 普通行是 URI：相对路径按清单自身的绝对地址解析，http(s) 地址统一换成代理地址；
//   - #EXT-X-KEY 等标签里的 URI="..." 属性同样改写；
//   - data: / skd: 等非 http(s) 地址与其它标签行原样保留。
func rewritePlaylist(body []byte, base *url.URL) []byte {
	text := strings.ReplaceAll(string(body), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var b strings.Builder
	b.Grow(len(body) + len(body)/4)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			b.WriteByte('\n')
		case strings.HasPrefix(trimmed, "#"):
			b.WriteString(rewriteURIAttrs(trimmed, base))
			b.WriteByte('\n')
		default:
			b.WriteString(rewriteRef(trimmed, base))
			b.WriteByte('\n')
		}
	}
	return []byte(strings.TrimRight(b.String(), "\n") + "\n")
}

func rewriteURIAttrs(line string, base *url.URL) string {
	if !strings.Contains(line, `URI="`) {
		return line
	}
	return uriAttrRe.ReplaceAllStringFunc(line, func(match string) string {
		raw := strings.TrimSuffix(strings.TrimPrefix(match, `URI="`), `"`)
		return `URI="` + rewriteRef(raw, base) + `"`
	})
}

func rewriteRef(raw string, base *url.URL) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	abs := base.ResolveReference(ref)
	if abs.Scheme != "http" && abs.Scheme != "https" || abs.Host == "" {
		return raw
	}
	return ProxyURL(abs.String())
}

func isManifestPath(path string) bool {
	return strings.HasSuffix(strings.ToLower(path), ".m3u8")
}
