package service

import (
	"context"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeCategoryRepo struct {
	AdminCatalogRepo
	rows  []mysql.CategoryRow
	saved int
}

func (f *fakeCategoryRepo) AdminListCategories(context.Context) ([]mysql.CategoryRow, error) {
	return f.rows, nil
}

func (f *fakeCategoryRepo) AdminSaveCategory(_ context.Context, c mysql.CategoryRow) (int, error) {
	f.saved++
	if c.ID == 0 {
		return 99, nil
	}
	return c.ID, nil
}

func TestSaveCategoryRejectsSelfParent(t *testing.T) {
	repo := &fakeCategoryRepo{rows: []mysql.CategoryRow{{ID: 3, Name: "电影"}}}
	_, err := NewAdminCatalogService(repo).SaveCategory(context.Background(), mysql.CategoryRow{
		ID: 3, ParentID: 3, Name: "电影",
	})
	if err == nil || !strings.Contains(err.Error(), "自己") {
		t.Fatalf("自指父分类必须被拒，实际 err=%v", err)
	}
	if repo.saved != 0 {
		t.Fatal("被拒时不该写库")
	}
}

func TestSaveCategoryRejectsMissingParentAndCycle(t *testing.T) {
	rows := []mysql.CategoryRow{
		{ID: 1, ParentID: 0, Name: "根"},
		{ID: 2, ParentID: 1, Name: "电影"},
		{ID: 3, ParentID: 2, Name: "动作片"},
	}
	repo := &fakeCategoryRepo{rows: rows}
	svc := NewAdminCatalogService(repo)
	if _, err := svc.SaveCategory(context.Background(), mysql.CategoryRow{
		ID: 2, ParentID: 999, Name: "电影",
	}); err == nil {
		t.Fatal("不存在的父分类必须被拒")
	}
	if _, err := svc.SaveCategory(context.Background(), mysql.CategoryRow{
		ID: 1, ParentID: 3, Name: "根",
	}); err == nil {
		t.Fatal("把父分类指到自己的下级必须被拒")
	}
	if id, err := svc.SaveCategory(context.Background(), mysql.CategoryRow{
		ID: 3, ParentID: 2, Name: "动作片",
	}); err != nil || id != 3 {
		t.Fatalf("合法父分类应保存成功: id=%d err=%v", id, err)
	}
}
