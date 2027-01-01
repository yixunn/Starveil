package handlers

import (
	"io"
	"log/slog"
	"net/http"
	"testing"
)

// TestAdminRouteVodOpsAreWired 片库运营工具的三条新路由必须挂上。
//
// 挡的是「前端有按钮、后端没路由」：批量改状态/分类、CSV 导出、死线路清理
// 少了哪条，界面点下去只会 404/action invalid，Go 编译不会报错。
func TestAdminRouteVodOpsAreWired(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := NewAdminRouter(nil, logger, AdminDeps{}, "")

	post, ok := r.table["vods/batch-update"][http.MethodPost]
	if !ok || post == nil {
		t.Fatal("vods/batch-update 未注册 POST 处理器")
	}
	if get := r.table["vods/batch-update"][http.MethodGet]; get != nil {
		t.Fatal("vods/batch-update 不应接受 GET")
	}
	export, ok := r.table["vods/export"][http.MethodGet]
	if !ok || export == nil {
		t.Fatal("vods/export 未注册 GET 处理器")
	}
	cleanup, ok := r.table["vods/cleanup-lines"][http.MethodPost]
	if !ok || cleanup == nil {
		t.Fatal("vods/cleanup-lines 未注册 POST 处理器")
	}
	if get := r.table["vods/cleanup-lines"][http.MethodGet]; get != nil {
		t.Fatal("vods/cleanup-lines 不应接受 GET：清理是写操作")
	}
}
