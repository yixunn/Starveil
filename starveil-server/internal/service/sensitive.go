package service

import (
	"os"
	"strings"
	"unicode"
)

// defaultSensitiveWords 是内置的兜底词表：只收明确的违法/诈骗/色情/赌博类高置信词，
// 避免把普通影视讨论里的正常用词卷入。运营可在 SENSITIVE_WORDS（逗号分隔）或
// SENSITIVE_WORDS_FILE（每行一个，支持 # 注释）里追加。
//
// 命中后的处置是「转待审」而不是「直接拒绝」：误伤时内容还在后台待审队列里，
// 运营可一键通过；同时不给发帖者一个可以试探词表的报错 oracle。
var defaultSensitiveWords = []string{
	"法轮功", "六四事件", "冰毒", "海洛因", "摇头丸", "裸聊", "约炮", "代孕",
	"办证刻章", "代开发票", "刷单返利", "兼职刷单", "网络赌博", "博彩平台",
	"六合彩", "赌球", "恐怖袭击", "暴恐视频",
}

// SensitiveFilter 是轻量的本地敏感词过滤器：小词表 + 归一化后的子串匹配。
//
// 归一化会做全角转半角、大小写折叠，并去掉空白、标点、符号与控制符，
// 因此「加 微 信」「#加*微信#」这类刻意拆字仍能命中；普通中文/英文文本不受影响。
type SensitiveFilter struct {
	words []string
}

// NewSensitiveFilter 构造过滤器：内置词 + 额外词，统一归一化去重。
func NewSensitiveFilter(extraWords []string) *SensitiveFilter {
	seen := make(map[string]struct{}, len(defaultSensitiveWords)+len(extraWords))
	words := make([]string, 0, len(defaultSensitiveWords)+len(extraWords))
	add := func(raw string) {
		w := normalizeSensitiveText(raw)
		if w == "" {
			return
		}
		if _, dup := seen[w]; dup {
			return
		}
		seen[w] = struct{}{}
		words = append(words, w)
	}
	for _, w := range defaultSensitiveWords {
		add(w)
	}
	for _, w := range extraWords {
		add(w)
	}
	return &SensitiveFilter{words: words}
}

// LoadSensitiveFilter 从环境变量读取追加词表；读不到文件时仍用内置词表。
//
// 配置损坏（文件不存在/不可读）不该让发帖接口 500，所以静默回落到内置词表，
// 仅由调用方（启动日志）决定是否告警。
func LoadSensitiveFilter() *SensitiveFilter {
	extra := splitSensitiveWords(os.Getenv("SENSITIVE_WORDS"))
	if path := strings.TrimSpace(os.Getenv("SENSITIVE_WORDS_FILE")); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			extra = append(extra, splitSensitiveWords(string(data))...)
		}
	}
	return NewSensitiveFilter(extra)
}

// splitSensitiveWords 按换行/中英文逗号/分号切词，忽略 # 开头的注释行。
func splitSensitiveWords(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == '，' || r == ';' || r == '；'
	})
	out := make([]string, 0, len(fields))
	for _, part := range fields {
		part = strings.TrimSpace(part)
		if part == "" || strings.HasPrefix(part, "#") {
			continue
		}
		out = append(out, part)
	}
	return out
}

// Match 判断文本是否命中任一敏感词。
func (f *SensitiveFilter) Match(text string) bool {
	if f == nil || len(f.words) == 0 {
		return false
	}
	norm := normalizeSensitiveText(text)
	if norm == "" {
		return false
	}
	for _, w := range f.words {
		if strings.Contains(norm, w) {
			return true
		}
	}
	return false
}

// normalizeSensitiveText 统一大小写/全角，并剔除空白、标点、符号与控制字符。
func normalizeSensitiveText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= '０' && r <= '９' {
			r = r - '０' + '0'
		} else if r >= 'Ａ' && r <= 'Ｚ' {
			r = r - 'Ａ' + 'A'
		} else if r >= 'ａ' && r <= 'ｚ' {
			r = r - 'ａ' + 'a'
		}
		if r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\ufeff' {
			continue
		}
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) || unicode.IsControl(r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
