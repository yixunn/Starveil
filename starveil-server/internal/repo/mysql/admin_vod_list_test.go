package mysql

import (
	"strings"
	"testing"
)

func TestAdminVodOrder(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"created", "v.created_at DESC, v.id DESC"},
		{"updated", "v.updated_at DESC, v.id DESC"},
		{"", "v.updated_at DESC, v.id DESC"},
		// 非白名单排序串必须退回默认，绝不透传进 SQL
		{"id; DROP TABLE vod", "v.updated_at DESC, v.id DESC"},
	}
	for _, c := range cases {
		if got := adminVodOrder(c.in); got != c.want {
			t.Fatalf("sort=%q 期望 %q 实际 %q", c.in, c.want, got)
		}
	}
}

// 质量筛选档位必须收口到固定 SQL 片段，未知值不筛选。
func TestAdminVodQualityCond(t *testing.T) {
	cases := map[string]string{
		"no_blurb":  "TRIM(COALESCE(v.blurb, '')) = ''",
		"dead_line": "e.status <> 'ready'",
		"duplicate": "v2.name_norm = v.name_norm",
	}
	for quality, want := range cases {
		if got := adminVodQualityCond(quality); !strings.Contains(got, want) {
			t.Fatalf("quality=%q 期望包含 %q，实际 %q", quality, want, got)
		}
	}
	if got := adminVodQualityCond(""); got != "" {
		t.Fatalf("空档位不应筛选: %q", got)
	}
	if got := adminVodQualityCond("x; DROP TABLE vod"); got != "" {
		t.Fatalf("未知档位必须忽略，绝不透传: %q", got)
	}
}
