package service

import (
	"context"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
)

// TestReportLineFailureDedupesSameReporter 钉住：同一身份当天对同一集同一线路只计一次，
// 否则匿名三次上报就能把任意一集打成 broken。
func TestReportLineFailureDedupesSameReporter(t *testing.T) {
	now := time.Now()
	lim := ratelimit.New(&memStore{}, nil).WithClock(func() time.Time { return now })
	repo := &fakeLineRepo{}
	svc := &AccountService{repo: repo, guard: lim, cool: NewContentGuard(lim)}

	out, err := svc.ReportLineFailure(context.Background(), 7, "1.1.1.1", 10, 0, 2)
	if err != nil || out.FailCount != 1 {
		t.Fatalf("首次上报应计数: out=%+v err=%v", out, err)
	}
	if repo.calls != 1 {
		t.Fatalf("首次上报应写库 1 次，实际 %d", repo.calls)
	}

	// 越过 30 秒冷却、但仍在 24 小时去重窗口内。
	now = now.Add(time.Minute)
	out, err = svc.ReportLineFailure(context.Background(), 7, "1.1.1.1", 10, 0, 2)
	if err != nil {
		t.Fatalf("重复上报不应报错: %v", err)
	}
	if out.Status != "already_reported" {
		t.Fatalf("重复上报应标记 already_reported，实际 %q", out.Status)
	}
	if repo.calls != 1 {
		t.Fatalf("同身份重复上报不应再写库，实际 %d 次", repo.calls)
	}

	// 另一张账号（不同身份）应能正常计数。
	out, err = svc.ReportLineFailure(context.Background(), 8, "1.1.1.1", 10, 0, 2)
	if err != nil || out.Status != "ready" {
		t.Fatalf("另一身份应正常计数: out=%+v err=%v", out, err)
	}
	if repo.calls != 2 {
		t.Fatalf("另一身份应再写库 1 次，实际 %d", repo.calls)
	}
}
