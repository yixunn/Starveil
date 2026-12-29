package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type countingVodReader struct {
	catCalls    atomic.Int32
	listCalls   atomic.Int32
	facetCalls  atomic.Int32
	detailCalls atomic.Int32
}

func (r *countingVodReader) List(_ context.Context, _ vod.Filter) ([]vod.Item, int, error) {
	r.listCalls.Add(1)
	return []vod.Item{{ID: 1, Name: "片子"}}, 1, nil
}

func (r *countingVodReader) Detail(_ context.Context, _ int, _ int) (vod.Detail, error) {
	r.detailCalls.Add(1)
	return vod.Detail{
		Item:    vod.Item{ID: 1, Name: "片子"},
		Related: []vod.Item{{ID: 2, Name: "相关"}},
		Sources: []vod.Source{{Index: 1, From: "line", Episodes: []vod.Episode{{Number: 1, URL: "https://cdn/a.m3u8"}}}},
	}, nil
}

func (r *countingVodReader) Categories(_ context.Context) ([]vod.Category, error) {
	r.catCalls.Add(1)
	return []vod.Category{{ID: 4, Name: "电影"}}, nil
}

func (r *countingVodReader) CategoryFacets(_ context.Context) (map[int]vod.CategoryExtend, error) {
	r.facetCalls.Add(1)
	return map[int]vod.CategoryExtend{4: {Area: []string{"中国大陆"}}}, nil
}

func TestVodServiceCachesCategoriesAndInvalidates(t *testing.T) {
	repo := &countingVodReader{}
	svc := NewVodService(repo)

	if _, err := svc.Categories(context.Background()); err != nil {
		t.Fatalf("首次查询分类失败: %v", err)
	}
	if _, err := svc.Categories(context.Background()); err != nil {
		t.Fatalf("二次查询分类失败: %v", err)
	}
	if got := repo.catCalls.Load(); got != 1 {
		t.Fatalf("命中缓存不应重查仓库: catCalls=%d, want 1", got)
	}

	svc.InvalidateCategories()
	if _, err := svc.Categories(context.Background()); err != nil {
		t.Fatalf("失效后重查失败: %v", err)
	}
	if got := repo.catCalls.Load(); got != 2 {
		t.Fatalf("失效后必须重查仓库: catCalls=%d, want 2", got)
	}
}

func TestVodServiceCachesBrowseButSkipsKeywordSearch(t *testing.T) {
	repo := &countingVodReader{}
	svc := NewVodService(repo)

	browse := vod.Filter{CategoryID: 4, Page: 1, Limit: 42}
	if _, err := svc.List(context.Background(), browse); err != nil {
		t.Fatalf("首次列表失败: %v", err)
	}
	if _, err := svc.List(context.Background(), browse); err != nil {
		t.Fatalf("二次列表失败: %v", err)
	}
	if got := repo.listCalls.Load(); got != 1 {
		t.Fatalf("筛选浏览应命中短时缓存: listCalls=%d, want 1", got)
	}

	search := vod.Filter{Keyword: "仙逆", Page: 1, Limit: 20}
	_, _ = svc.List(context.Background(), search)
	_, _ = svc.List(context.Background(), search)
	if got := repo.listCalls.Load(); got != 3 {
		t.Fatalf("关键词搜索不应走浏览缓存: listCalls=%d, want 3", got)
	}
}

func TestVodServiceCachesDetailAndIsolatesCallerMutation(t *testing.T) {
	repo := &countingVodReader{}
	svc := NewVodService(repo)

	first, err := svc.Detail(context.Background(), 1, 20)
	if err != nil {
		t.Fatalf("首次详情失败: %v", err)
	}
	// 模拟 handler 付费墙就地改写：不应污染缓存里的共享切片。
	first.Sources[0].Episodes[0].URL = ""
	first.Sources[0].Episodes[0].Locked = true
	first.Related[0].Name = "被改"

	second, err := svc.Detail(context.Background(), 1, 20)
	if err != nil {
		t.Fatalf("二次详情失败: %v", err)
	}
	if got := repo.detailCalls.Load(); got != 1 {
		t.Fatalf("命中缓存不应重查仓库: detailCalls=%d, want 1", got)
	}
	if second.Sources[0].Episodes[0].URL != "https://cdn/a.m3u8" || second.Sources[0].Episodes[0].Locked {
		t.Fatalf("缓存结果被调用方改写污染: %+v", second.Sources[0].Episodes[0])
	}
	if second.Related[0].Name != "相关" {
		t.Fatalf("相关推荐切片被调用方改写污染: %+v", second.Related[0])
	}

	svc.InvalidateCategories()
	if _, err := svc.Detail(context.Background(), 1, 20); err != nil {
		t.Fatalf("失效后详情失败: %v", err)
	}
	if got := repo.detailCalls.Load(); got != 2 {
		t.Fatalf("失效后必须重查仓库: detailCalls=%d, want 2", got)
	}
}

type countingRankRepo struct {
	ClientContentRepo
	calls atomic.Int32
	err   error
}

func (r *countingRankRepo) RankCatalog(_ context.Context, _, _, _ int) ([]mysql.RankGroupRow, error) {
	r.calls.Add(1)
	if r.err != nil {
		return nil, r.err
	}
	return []mysql.RankGroupRow{{TypeID: 4, TypeName: "电影"}}, nil
}

func TestClientContentServiceCachesRankAndSkipsErrors(t *testing.T) {
	repo := &countingRankRepo{err: errors.New("db down")}
	svc := NewClientContentService(repo, nil)

	if _, err := svc.RankCatalog(context.Background(), 14, 0); err == nil {
		t.Fatal("仓库报错应向上传递")
	}
	repo.err = nil
	if _, err := svc.RankCatalog(context.Background(), 14, 0); err != nil {
		t.Fatalf("错误不应该被缓存，恢复后应成功: %v", err)
	}
	if _, err := svc.RankCatalog(context.Background(), 14, 0); err != nil {
		t.Fatalf("命中榜单缓存不应失败: %v", err)
	}
	if got := repo.calls.Load(); got != 2 {
		t.Fatalf("首次失败 + 二次成功 + 三次命中缓存应共调用 2 次仓库，实际 %d", got)
	}
}
