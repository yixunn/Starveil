package service

import (
	"context"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeLiveOpsRepo struct {
	AdminOpsRepo
	groupExists map[int]bool
	saved       int
}

func (f *fakeLiveOpsRepo) LiveGroupExists(_ context.Context, id int) (bool, error) {
	return f.groupExists[id], nil
}

func (f *fakeLiveOpsRepo) SaveLive(_ context.Context, _ mysql.LiveRow) (int, error) {
	f.saved++
	return 1, nil
}

// TestSaveLiveRejectsMissingGroup 直播源不能挂在不存在的分组上。
func TestSaveLiveRejectsMissingGroup(t *testing.T) {
	repo := &fakeLiveOpsRepo{groupExists: map[int]bool{}}
	svc := NewAdminOpsService(repo)
	_, err := svc.SaveLive(context.Background(), mysql.LiveRow{
		Name: "测试台", GroupID: 999999, URL: "https://example.com/live.m3u8", Status: "published",
	})
	if err == nil {
		t.Fatal("不存在的直播分组必须被拒")
	}
	if repo.saved != 0 {
		t.Fatal("校验失败时不能落库")
	}
}

// TestSaveLiveAllowsExistingGroupOrZero 存在的分组与不分组（0）都要放行。
func TestSaveLiveAllowsExistingGroupOrZero(t *testing.T) {
	repo := &fakeLiveOpsRepo{groupExists: map[int]bool{3: true}}
	svc := NewAdminOpsService(repo)
	for _, gid := range []int{0, 3} {
		if _, err := svc.SaveLive(context.Background(), mysql.LiveRow{
			Name: "测试台", GroupID: gid, URL: "https://example.com/live.m3u8", Status: "published",
		}); err != nil {
			t.Fatalf("group_id=%d 应放行，实际 %v", gid, err)
		}
	}
	if repo.saved != 2 {
		t.Fatalf("应落库两次，实际 %d", repo.saved)
	}
}
