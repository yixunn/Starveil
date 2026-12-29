package service

import (
	"context"
	"testing"
)

func TestSensitiveFilterMatchesNormalizedVariants(t *testing.T) {
	f := NewSensitiveFilter([]string{"测试敏感词"})

	normal := []string{
		"这部电影节奏很好，推荐观看！",
		"Nice movie, highly recommended.",
		"第12集更新了，来看看剧情。",
		"",
		"   ",
	}
	for _, text := range normal {
		if f.Match(text) {
			t.Fatalf("正常文本被误判：%q", text)
		}
	}

	blocked := []string{
		"这里有刷单返利广告",
		"加 微 信：刷—单—返—利",
		"ＴＥＳＴ测试敏感词", // 全角 + 大小写归一
		"测 试 敏 感 词",
		"网络\u200b赌博",
	}
	for _, text := range blocked {
		if !f.Match(text) {
			t.Fatalf("敏感文本未命中：%q", text)
		}
	}
}

func TestLoadSensitiveFilterReadsEnv(t *testing.T) {
	t.Setenv("SENSITIVE_WORDS", "自定义词甲,自定义词乙")
	t.Setenv("SENSITIVE_WORDS_FILE", "")
	f := LoadSensitiveFilter()
	if !f.Match("含 自 定 义 词 甲") {
		t.Fatal("SENSITIVE_WORDS 中的词应生效")
	}
	if !f.Match("这里有网络赌博") {
		t.Fatal("内置词表应保留")
	}
	if f.Match("今天天气不错，去公园散步") {
		t.Fatal("正常文本不应命中")
	}
}

func TestSplitSensitiveWordsSkipsComments(t *testing.T) {
	words := splitSensitiveWords("# 注释\n词A\n词B,词C；词D\n\n")
	want := []string{"词A", "词B", "词C", "词D"}
	if len(words) != len(want) {
		t.Fatalf("词数 = %v，期望 %v", words, want)
	}
	for i := range want {
		if words[i] != want[i] {
			t.Fatalf("第 %d 个词 = %q，期望 %q", i, words[i], want[i])
		}
	}
}

type fakeGbookRepo struct {
	ClientContentRepo
	called  bool
	content string
	pending bool
}

func (f *fakeGbookRepo) AddGbook(_ context.Context, _ int64, content string, pending bool) (int64, error) {
	f.called = true
	f.content = content
	f.pending = pending
	return 1, nil
}

func TestAddGbookForcesPendingOnSensitiveHit(t *testing.T) {
	repo := &fakeGbookRepo{}
	svc := NewClientContentService(repo, nil)

	if _, err := svc.AddGbook(context.Background(), 7, "这是一条正常留言，支持一下！", ""); err != nil {
		t.Fatalf("正常留言不应失败：%v", err)
	}
	if repo.pending {
		t.Fatal("正常留言应保持已发布，不该转待审")
	}

	if _, err := svc.AddGbook(context.Background(), 7, "加 微 信 做 刷 单 返 利", ""); err != nil {
		t.Fatalf("命中敏感词的留言不应直接报错：%v", err)
	}
	if !repo.pending {
		t.Fatal("命中敏感词的留言应转待审")
	}
}
