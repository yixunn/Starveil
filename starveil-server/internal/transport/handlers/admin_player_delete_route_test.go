package handlers

import (
	"io"
	"log/slog"
	"net/http"
	"testing"
)

// TestAdminRoutePlayerDeleteIsWired 播放器删除必须走 DELETE /admin/api/players/{id}。
//
// 与片库删除的回归点不同：播放器的删除 handler 早已存在，但资源名没登记进
// deleters 表，线上 DELETE 会统一落到「参数错误」。这里直接盯 deleter 表。
func TestAdminRoutePlayerDeleteIsWired(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := NewAdminRouter(nil, logger, AdminDeps{}, "")

	if r.deleter("players") == nil {
		t.Fatal("players 未登记删除处理器：DELETE /admin/api/players/{id} 会返回参数错误")
	}
	if r.table["players"][http.MethodGet] == nil {
		t.Fatal("players 丢了 GET 列表处理器")
	}
	if r.table["players"][http.MethodPost] == nil {
		t.Fatal("players 丢了 POST 保存处理器")
	}
}

// TestAdminRouteCollectSourceDeleteIsWired 采集源删除必须走 DELETE /admin/api/collect/sources/{id}。
func TestAdminRouteCollectSourceDeleteIsWired(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := NewAdminRouter(nil, logger, AdminDeps{}, "")

	if r.deleter("collect/sources") == nil {
		t.Fatal("collect/sources 未登记删除处理器：采集源页的删除按钮会返回参数错误")
	}
}
