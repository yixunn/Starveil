package service

import (
	"context"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// stubAdminHomeRepo 供 SaveBlock 单测使用：只记录 UpsertBlock 收到的行。
type stubAdminHomeRepo struct{ saved mysql.BlockRow }

func (s *stubAdminHomeRepo) ListBanners(context.Context) ([]mysql.BannerRow, error) { return nil, nil }
func (s *stubAdminHomeRepo) UpsertBanner(context.Context, mysql.BannerRow) (int, error) {
	return 0, nil
}
func (s *stubAdminHomeRepo) DeleteBanner(context.Context, int) error              { return nil }
func (s *stubAdminHomeRepo) ListBlocks(context.Context) ([]mysql.BlockRow, error) { return nil, nil }
func (s *stubAdminHomeRepo) UpsertBlock(_ context.Context, b mysql.BlockRow) (int, error) {
	s.saved = b
	return 1, nil
}
func (s *stubAdminHomeRepo) DeleteBlock(context.Context, int) error             { return nil }
func (s *stubAdminHomeRepo) ListLinks(context.Context) ([]mysql.LinkRow, error) { return nil, nil }
func (s *stubAdminHomeRepo) UpsertLink(context.Context, mysql.LinkRow) (int, error) {
	return 0, nil
}
func (s *stubAdminHomeRepo) DeleteLink(context.Context, int) error                 { return nil }
func (s *stubAdminHomeRepo) SaveSettings(context.Context, map[string]string) error { return nil }
func (s *stubAdminHomeRepo) ListSettings(context.Context) ([]mysql.SettingPair, error) {
	return nil, nil
}

// 后台首页装修里标题可以留空（读侧回落 DefaultTitle），这里锁住保存端别再用必填拒绝。
func TestSaveBlockAllowsEmptyTitle(t *testing.T) {
	repo := &stubAdminHomeRepo{}
	svc := NewAdminHomeService(repo)
	if _, err := svc.SaveBlock(context.Background(), mysql.BlockRow{Slot: "featured", Status: "published"}); err != nil {
		t.Fatalf("留空标题应允许保存: %v", err)
	}
	if _, err := svc.SaveBlock(context.Background(), mysql.BlockRow{Slot: "featured", Title: strings.Repeat("长", 101), Status: "published"}); err == nil {
		t.Fatal("超长标题应被拒绝")
	}
}
