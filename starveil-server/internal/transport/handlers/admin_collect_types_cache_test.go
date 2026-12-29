package handlers

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
)

func TestSourceTypesCacheCachesSuccessAndMergesConcurrentLoads(t *testing.T) {
	cache := newSourceTypesCache()
	var calls int32
	release := make(chan struct{})
	load := func(context.Context) ([]collect.SourceType, error) {
		atomic.AddInt32(&calls, 1)
		<-release
		return []collect.SourceType{{Name: "电影"}}, nil
	}
	var wg sync.WaitGroup
	results := make([][]collect.SourceType, 5)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			list, err := cache.get(context.Background(), 1, load)
			if err != nil || len(list) != 1 {
				t.Errorf("并发取分类失败: list=%v err=%v", list, err)
			}
			results[i] = list
		}(i)
	}
	time.Sleep(30 * time.Millisecond)
	close(release)
	wg.Wait()
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("并发请求应合并成一次外网拉取，实际 %d 次", got)
	}
	if _, err := cache.get(context.Background(), 1, load); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("TTL 内应命中缓存，实际拉取 %d 次", got)
	}
}

func TestSourceTypesCacheDoesNotCacheErrors(t *testing.T) {
	cache := newSourceTypesCache()
	var calls int32
	fail := errors.New("boom")
	_, err := cache.get(context.Background(), 2, func(context.Context) ([]collect.SourceType, error) {
		atomic.AddInt32(&calls, 1)
		return nil, fail
	})
	if !errors.Is(err, fail) {
		t.Fatalf("应透传加载错误，实际 %v", err)
	}
	if _, err := cache.get(context.Background(), 2, func(context.Context) ([]collect.SourceType, error) {
		atomic.AddInt32(&calls, 1)
		return []collect.SourceType{{Name: "动作"}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("失败结果不该被缓存，实际加载 %d 次", got)
	}
	cache.invalidate(2)
	before := atomic.LoadInt32(&calls)
	if _, err := cache.get(context.Background(), 2, func(context.Context) ([]collect.SourceType, error) {
		atomic.AddInt32(&calls, 1)
		return []collect.SourceType{{Name: "动作"}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&calls) != before+1 {
		t.Fatal("invalidate 后应重新拉取")
	}
}
