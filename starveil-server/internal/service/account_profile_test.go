package service

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type profileRepo struct {
	AccountRepo
	nickname string
	avatar   string
}

func (f *profileRepo) UpdateNickname(_ context.Context, _ int64, nickname string) error {
	f.nickname = nickname
	return nil
}

func (f *profileRepo) UpdateAvatar(_ context.Context, _ int64, url string) error {
	f.avatar = url
	return nil
}

func TestUpdateNicknameValidation(t *testing.T) {
	repo := &profileRepo{}
	svc := NewAccountService(repo, nil, nil)

	if err := svc.UpdateNickname(context.Background(), 7, "  新昵称  "); err != nil {
		t.Fatalf("合法昵称不应失败：%v", err)
	}
	if repo.nickname != "新昵称" {
		t.Fatalf("昵称应 trim 后写入，实际 %q", repo.nickname)
	}

	if err := svc.UpdateNickname(context.Background(), 7, "   "); !errors.Is(err, ErrWeakInput) {
		t.Fatalf("空昵称应返回 ErrWeakInput，实际 %v", err)
	}
	if err := svc.UpdateNickname(context.Background(), 7, strings.Repeat("字", 33)); !errors.Is(err, ErrWeakInput) {
		t.Fatalf("超过 32 字的昵称应拒绝，实际 %v", err)
	}
	if err := svc.UpdateNickname(context.Background(), 7, strings.Repeat("字", 32)); err != nil {
		t.Fatalf("32 字昵称应通过，实际 %v", err)
	}
}

func TestSetAvatarValidation(t *testing.T) {
	repo := &profileRepo{}
	svc := NewAccountService(repo, nil, nil)

	if err := svc.SetAvatar(context.Background(), 7, "/uploads/avatar/u7.jpg"); err != nil {
		t.Fatalf("合法头像地址不应失败：%v", err)
	}
	if repo.avatar != "/uploads/avatar/u7.jpg" {
		t.Fatalf("头像地址未写入，实际 %q", repo.avatar)
	}
	if err := svc.SetAvatar(context.Background(), 7, ""); !errors.Is(err, ErrWeakInput) {
		t.Fatalf("空头像地址应拒绝，实际 %v", err)
	}
}

// TestUpdateNicknameSanitizesInvalidUTF8：客户端按字节截断会切出半个多字节字符，
// 非法 UTF-8 直接写库会被 MySQL 拒收（用户看到 500）；应先剔除非法字节再保存。
func TestUpdateNicknameSanitizesInvalidUTF8(t *testing.T) {
	repo := &profileRepo{}
	svc := NewAccountService(repo, nil, nil)

	if err := svc.UpdateNickname(context.Background(), 7, "\xe6\xb5\x8b\xe8\xaf\x95\xe4\xb8"); err != nil {
		t.Fatalf("半截多字节昵称应清洗后保存，实际 %v", err)
	}
	if repo.nickname != "测试" {
		t.Fatalf("非法字节应被剔除，实际 %q", repo.nickname)
	}
	if err := svc.UpdateNickname(context.Background(), 7, "\xe4\xb8"); !errors.Is(err, ErrWeakInput) {
		t.Fatalf("清洗后为空应返回 ErrWeakInput，实际 %v", err)
	}
}
