package service

import (
	"context"
	"errors"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// fakeVodOpsRepo 只实现批量更新与清理用到的仓库方法。
type fakeVodOpsRepo struct {
	AdminManageRepo
	categories map[int]bool
	updatedIDs []int
	updatedSt  string
	updatedCt  int
	updateN    int
	cleaned    bool
}

func (f *fakeVodOpsRepo) AdminCategoryExists(_ context.Context, id int) (bool, error) {
	return f.categories[id], nil
}

func (f *fakeVodOpsRepo) AdminBatchUpdateVods(
	_ context.Context, ids []int, status string, categoryID int,
) (int, error) {
	f.updatedIDs = ids
	f.updatedSt = status
	f.updatedCt = categoryID
	return f.updateN, nil
}

func (f *fakeVodOpsRepo) AdminCleanupDeadLines(_ context.Context) (mysql.DeadLineCleanupResult, error) {
	f.cleaned = true
	return mysql.DeadLineCleanupResult{Lines: 2, Episodes: 10, VodsOffline: 1}, nil
}

func TestBatchUpdateVodsValidatesBeforeWriting(t *testing.T) {
	cases := []struct {
		name     string
		ids      []int
		status   string
		category int
	}{
		{"空 id", nil, "offline", 0},
		{"只有非法 id", []int{0, -1}, "offline", 0},
		{"状态分类都没给", []int{1}, "", 0},
		{"状态非法", []int{1}, "unknown", 0},
		{"目标分类不存在", []int{1}, "", 9},
	}
	for _, c := range cases {
		repo := &fakeVodOpsRepo{categories: map[int]bool{}}
		svc := NewAdminManageService(repo)
		if _, err := svc.BatchUpdateVods(context.Background(), c.ids, c.status, c.category); err == nil {
			t.Fatalf("%s：应当拒绝", c.name)
		} else {
			var bad InvalidInput
			if !errors.As(err, &bad) {
				t.Fatalf("%s：必须是 InvalidInput，实际 %T %v", c.name, err, err)
			}
		}
		if repo.updatedIDs != nil {
			t.Fatalf("%s：拒绝时不能写库，实际写了 %v", c.name, repo.updatedIDs)
		}
	}
}

func TestBatchUpdateVodsPassesCleanIDs(t *testing.T) {
	repo := &fakeVodOpsRepo{categories: map[int]bool{7: true}, updateN: 2}
	svc := NewAdminManageService(repo)
	n, err := svc.BatchUpdateVods(context.Background(), []int{3, 0, 3, 5}, "offline", 7)
	if err != nil {
		t.Fatalf("批量更新失败: %v", err)
	}
	if n != 2 {
		t.Fatalf("应返回仓库命中的行数 2，实际 %d", n)
	}
	if len(repo.updatedIDs) != 2 || repo.updatedIDs[0] != 3 || repo.updatedIDs[1] != 5 {
		t.Fatalf("应去重去坏 id 后下单，实际 %v", repo.updatedIDs)
	}
	if repo.updatedSt != "offline" || repo.updatedCt != 7 {
		t.Fatalf("状态/分类未正确传递: %q %d", repo.updatedSt, repo.updatedCt)
	}
}

func TestVodsForExportUsesExportLimit(t *testing.T) {
	repo := &exportVodRepo{total: ExportRowLimit + 1}
	svc := NewAdminManageService(repo)
	_, truncated, err := svc.VodsForExport(context.Background(), mysql.AdminVodFilter{Quality: "dead_line"})
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if repo.gotLimit != ExportRowLimit || repo.gotPage != 1 {
		t.Fatalf("导出应走全量上限: limit=%d page=%d", repo.gotLimit, repo.gotPage)
	}
	if repo.gotQuality != "dead_line" {
		t.Fatalf("质量筛选必须带进导出: %q", repo.gotQuality)
	}
	if !truncated {
		t.Fatal("总数超过上限时应标记 truncated")
	}
}

type exportVodRepo struct {
	AdminManageRepo
	total      int
	gotLimit   int
	gotPage    int
	gotQuality string
}

func (r *exportVodRepo) AdminListVods(
	_ context.Context, f mysql.AdminVodFilter,
) ([]mysql.AdminVodRow, int, error) {
	r.gotLimit, r.gotPage, r.gotQuality = f.Limit, f.Page, f.Quality
	return nil, r.total, nil
}
