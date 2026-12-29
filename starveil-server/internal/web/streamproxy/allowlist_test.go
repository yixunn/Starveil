package streamproxy

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestAllowListExactAndSubdomain(t *testing.T) {
	allow := NewAllowList([]string{"v.FengBao14.com."}, nil, time.Minute)
	if !allow.Allowed(context.Background(), "v.fengbao14.com") {
		t.Fatal("静态白名单应命中（大小写与末尾点应归一化）")
	}
	if !allow.Allowed(context.Background(), "cdn.v.fengbao14.com") {
		t.Fatal("已登记主机的子域名应放行")
	}
	if allow.Allowed(context.Background(), "evil.example.com") {
		t.Fatal("白名单外域名必须拒绝")
	}
	if allow.Allowed(context.Background(), "notfengbao14.com") {
		t.Fatal("后缀相近但并非子域名必须拒绝")
	}
	if allow.Allowed(context.Background(), "") {
		t.Fatal("空 host 必须拒绝")
	}
}

func TestAllowListNilIsClosed(t *testing.T) {
	var allow *AllowList
	if allow.Allowed(context.Background(), "v.fengbao14.com") {
		t.Fatal("nil 白名单必须 fail-closed")
	}
}

func TestAllowListLoadsAndRefreshes(t *testing.T) {
	var calls int32
	allow := NewAllowList(nil, func(context.Context) ([]string, error) {
		atomic.AddInt32(&calls, 1)
		return []string{"s3.bfllvip.com"}, nil
	}, time.Minute)
	allow.now = func() time.Time { return time.Unix(1700000000, 0) }
	if !allow.Allowed(context.Background(), "s3.bfllvip.com") {
		t.Fatal("动态加载的域名应放行")
	}
	if !allow.Allowed(context.Background(), "s3.bfllvip.com") {
		t.Fatal("缓存期内应继续放行")
	}
	if calls != 1 {
		t.Fatalf("缓存期内不应重复加载，实际加载 %d 次", calls)
	}
	allow.now = func() time.Time { return time.Unix(1700000100, 0) }
	if !allow.Allowed(context.Background(), "s3.bfllvip.com") {
		t.Fatal("过期后刷新应继续放行")
	}
	if calls != 2 {
		t.Fatalf("过期后应重新加载一次，实际加载 %d 次", calls)
	}
}

func TestAllowListKeepsStaleOnError(t *testing.T) {
	var fail atomic.Bool
	now := time.Unix(1700000000, 0)
	allow := NewAllowList(nil, func(context.Context) ([]string, error) {
		if fail.Load() {
			return nil, errors.New("db down")
		}
		return []string{"s3.bfllvip.com"}, nil
	}, time.Minute)
	allow.now = func() time.Time { return now }
	if !allow.Allowed(context.Background(), "s3.bfllvip.com") {
		t.Fatal("首次加载应放行")
	}
	fail.Store(true)
	now = now.Add(2 * time.Minute)
	if !allow.Allowed(context.Background(), "s3.bfllvip.com") {
		t.Fatal("加载失败时应沿用旧快照")
	}
	if allow.Allowed(context.Background(), "other.example.com") {
		t.Fatal("加载失败也不能放行白名单外的域名")
	}
}

func TestNormalizeHost(t *testing.T) {
	cases := map[string]string{
		"Example.COM.":       "example.com",
		"example.com:443":    "example.com",
		"":                   "",
		"http://a.example":   "",
		"bad host":           "",
		"  s3.bfllvip.com  ": "s3.bfllvip.com",
	}
	for in, want := range cases {
		if got := normalizeHost(in); got != want {
			t.Fatalf("normalizeHost(%q) = %q，期望 %q", in, got, want)
		}
	}
}
