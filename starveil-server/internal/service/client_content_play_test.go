package service

import (
	"context"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
)

type fakePlayRepo struct {
	ClientContentRepo
	calls int
}

func (f *fakePlayRepo) RecordPlay(context.Context, int) error {
	f.calls++
	return nil
}

// TestRecordPlayDedupesSameIdentity 钉住：同一身份 10 分钟内对同一部片只记一次播放，
// 避免匿名接口被循环调用刷榜。
func TestRecordPlayDedupesSameIdentity(t *testing.T) {
	now := time.Now()
	lim := ratelimit.New(&memStore{}, nil).WithClock(func() time.Time { return now })
	repo := &fakePlayRepo{}
	svc := NewClientContentService(repo, NewContentGuard(lim))

	if err := svc.RecordPlay(context.Background(), 5, 0, "2.2.2.2"); err != nil {
		t.Fatalf("首次播放记录失败: %v", err)
	}
	if repo.calls != 1 {
		t.Fatalf("首次播放应写库 1 次，实际 %d", repo.calls)
	}
	if err := svc.RecordPlay(context.Background(), 5, 0, "2.2.2.2"); err != nil {
		t.Fatalf("重复播放不应报错: %v", err)
	}
	if repo.calls != 1 {
		t.Fatalf("同身份窗口内重复播放不应再写库，实际 %d", repo.calls)
	}
	// 换一部片应正常计数。
	if err := svc.RecordPlay(context.Background(), 6, 0, "2.2.2.2"); err != nil {
		t.Fatalf("另一部片播放记录失败: %v", err)
	}
	if repo.calls != 2 {
		t.Fatalf("另一部片应写库，实际 %d", repo.calls)
	}
	// 窗口过期后可再次计数。
	now = now.Add(playDedupeWindow + time.Second)
	if err := svc.RecordPlay(context.Background(), 5, 0, "2.2.2.2"); err != nil {
		t.Fatalf("窗口过期后播放记录失败: %v", err)
	}
	if repo.calls != 3 {
		t.Fatalf("窗口过期后应重新计数，实际 %d", repo.calls)
	}
}
