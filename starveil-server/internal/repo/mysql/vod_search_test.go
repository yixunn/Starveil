package mysql

import (
	"context"
	"strings"
	"testing"
)

// 搜索关键词必须覆盖片名、演员、导演与类型四列。
//
// 回归点：只查 vod.name 时，前端 placeholder 写着「搜索片名、演员或关键词」，
// 搜演员名/题材词（片库里有）却 0 结果。db=nil 走 LIKE 降级路径。
func TestKeywordSearchConditionCoversActorDirectorClass(t *testing.T) {
	cond, args := keywordSearchCondition(context.Background(), nil, "成龙")
	for _, col := range []string{"v.name LIKE ?", "v.actor LIKE ?", "v.director LIKE ?", "v.class LIKE ?"} {
		if !strings.Contains(cond, col) {
			t.Fatalf("搜索条件缺少 %q: %s", col, cond)
		}
	}
	if len(args) != 4 {
		t.Fatalf("四个字段应各带一个参数，实际 %d 个: %+v", len(args), args)
	}
	for i, a := range args {
		if a != "%成龙%" {
			t.Fatalf("第 %d 个参数应为 %%成龙%%，实际 %v", i, a)
		}
	}
	if !strings.HasPrefix(cond, "(") || !strings.HasSuffix(cond, ")") {
		t.Fatalf("OR 条件必须整体加括号，否则 AND 优先级会漏筛: %s", cond)
	}
}

// 关键词里的 LIKE 通配符必须转义，避免搜 "%" 命中全库。
func TestKeywordSearchConditionEscapesWildcard(t *testing.T) {
	cond, args := keywordSearchCondition(context.Background(), nil, "100%")
	if !strings.Contains(cond, "v.actor LIKE ?") {
		t.Fatalf("缺少演员条件: %s", cond)
	}
	if args[1] != "%100\\%%" {
		t.Fatalf("通配符未转义: %v", args[1])
	}
}
