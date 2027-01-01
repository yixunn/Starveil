package collect

import "testing"

func TestParseDurationSeconds(t *testing.T) {
	cases := map[string]int{
		"93分钟":     93 * 60,
		"45分钟":     45 * 60,
		"1小时30分钟":  90 * 60,
		"1时30分":    90 * 60,
		"01:30:00": 90 * 60,
		"45:00":    45 * 60,
		"90":       90 * 60,
		"5400":     5400,
		"45m":      45 * 60,
		"1h30m":    90 * 60,
		"":         0,
		"未知":       0,
		"0":        0,
		"0分钟":      0,
		"999小时":    0,
	}
	for raw, want := range cases {
		if got := parseDurationSeconds(raw); got != want {
			t.Fatalf("parseDurationSeconds(%q) = %d，期望 %d", raw, got, want)
		}
	}
}

func TestConvertCarriesDurationFromSource(t *testing.T) {
	got, err := Convert(SourceItem{VodName: "测试片", VodDuration: "93分钟"})
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if got.DurationSeconds != 93*60 {
		t.Fatalf("DurationSeconds = %d，期望 %d", got.DurationSeconds, 93*60)
	}
	missing, err := Convert(SourceItem{VodName: "无片长片"})
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if missing.DurationSeconds != 0 {
		t.Fatalf("源站未给片长应保持 0，实际 %d", missing.DurationSeconds)
	}
}

func TestParseJSONCarriesDuration(t *testing.T) {
	raw := []byte(`{"code":1,"list":[{"vod_id":1,"vod_name":"测试","vod_duration":"93分钟"}]}`)
	items, _, _, err := parseJSON(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(items) != 1 || items[0].VodDuration != "93分钟" {
		t.Fatalf("vod_duration 未解析: %+v", items)
	}
	got, err := Convert(items[0])
	if err != nil || got.DurationSeconds != 93*60 {
		t.Fatalf("转换片长错误: %+v err=%v", got, err)
	}
}
