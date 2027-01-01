package service

import (
	"context"
	"testing"
	"time"
)

type fakeViewRepo struct {
	AccountRepo
	total, awarded int
	gotSeconds     int
	gotStep        int
}

func (f *fakeViewRepo) SettingInt(_ context.Context, key string, def int) (int, error) {
	if key == "view_seconds_award_step" {
		return 60, nil
	}
	return def, nil
}

func (f *fakeViewRepo) AddViewSeconds(_ context.Context, _ int64, _ time.Time, seconds, step int) (int, int, error) {
	f.gotSeconds, f.gotStep = seconds, step
	return f.total, f.awarded, nil
}

func TestViewSecondsForwardsStepAndAward(t *testing.T) {
	repo := &fakeViewRepo{total: 120, awarded: 1}
	svc := NewAccountService(repo, nil, nil)

	total, awarded, err := svc.ViewSeconds(context.Background(), 1, 60)
	if err != nil {
		t.Fatalf("ViewSeconds failed: %v", err)
	}
	if repo.gotSeconds != 60 || repo.gotStep != 60 {
		t.Fatalf("应把上报秒数与步长透传给仓库，实际 seconds=%d step=%d", repo.gotSeconds, repo.gotStep)
	}
	if total != 120 || awarded != 1 {
		t.Fatalf("应返回仓库累计值与发分数，实际 total=%d awarded=%v", total, awarded)
	}
}

func TestViewSecondsClampsTotal(t *testing.T) {
	repo := &fakeViewRepo{total: maxViewSecondsPerDay + 100, awarded: 0}
	svc := NewAccountService(repo, nil, nil)

	total, _, err := svc.ViewSeconds(context.Background(), 1, 60)
	if err != nil {
		t.Fatalf("ViewSeconds failed: %v", err)
	}
	if total != maxViewSecondsPerDay {
		t.Fatalf("累计秒数应封顶到 24 小时，实际 %d", total)
	}
}
