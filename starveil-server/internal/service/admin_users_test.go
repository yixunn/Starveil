package service

import (
	"context"
	"testing"
)

// fakeAdminUsersRepo 只覆盖停用/删除路径需要的方法。
type fakeAdminUsersRepo struct {
	AdminUsersRepo
	status     map[int]string
	active     int
	deleted    []int
	selfID     int
	revokedIDs []int
}

func (f *fakeAdminUsersRepo) SessionAdminID(_ context.Context, _ string) (int, error) {
	return f.selfID, nil
}

func (f *fakeAdminUsersRepo) AdminUserStatus(_ context.Context, id int) (string, error) {
	return f.status[id], nil
}

func (f *fakeAdminUsersRepo) CountAdminUsers(_ context.Context) (int, error) {
	return f.active, nil
}

func (f *fakeAdminUsersRepo) DeleteAdminUser(_ context.Context, id int) error {
	f.deleted = append(f.deleted, id)
	return nil
}

// TestDeleteDisabledAdminAllowed 停用中的管理员可以删除，即使当前只剩一个启用管理员。
//
// 最后一人保护针对的是"启用中的管理员数量会减少"，删除一个已经停用的账号不影响
// 任何人的登录能力；旧实现按启用数直接拒绝，导致停用过的测试账号永远删不掉。
func TestDeleteDisabledAdminAllowed(t *testing.T) {
	repo := &fakeAdminUsersRepo{
		selfID: 1,
		status: map[int]string{2: "disabled"},
		active: 1,
	}
	svc := NewAdminUsersService(repo)
	if err := svc.Delete(context.Background(), "tok", 2); err != nil {
		t.Fatalf("停用账号应允许删除，实际 %v", err)
	}
	if len(repo.deleted) != 1 || repo.deleted[0] != 2 {
		t.Fatalf("应删除 id=2，实际 %v", repo.deleted)
	}
}

// TestDeleteLastActiveAdminRejected 最后一个启用管理员仍受保护。
func TestDeleteLastActiveAdminRejected(t *testing.T) {
	repo := &fakeAdminUsersRepo{
		selfID: 1,
		status: map[int]string{2: "active"},
		active: 1,
	}
	svc := NewAdminUsersService(repo)
	if err := svc.Delete(context.Background(), "tok", 2); err == nil {
		t.Fatal("删除最后一个启用管理员必须被拒")
	}
	if len(repo.deleted) != 0 {
		t.Fatalf("被拒时不能删除，实际 %v", repo.deleted)
	}
}
