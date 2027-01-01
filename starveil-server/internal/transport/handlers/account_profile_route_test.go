package handlers

import (
	"net/http"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/transport"
)

// TestProfileUpdateRoutes 钉住 C 端资料编辑依赖的两条路由：
// 改昵称 POST v1.user/index、传头像 POST v1.upload/user（旧路径 v1.user/upload 保留兼容）。
func TestProfileUpdateRoutes(t *testing.T) {
	d := transport.NewDispatcher()
	(&Account{}).Register(d)

	if _, ok := d.Lookup(http.MethodPost, "v1.user", "index"); !ok {
		t.Fatal("POST v1.user/index（改昵称）未注册")
	}
	if _, ok := d.Lookup(http.MethodPost, "v1.upload", "user"); !ok {
		t.Fatal("POST v1.upload/user（头像上传）未注册")
	}
	if _, ok := d.Lookup(http.MethodPost, "v1.user", "upload"); !ok {
		t.Fatal("POST v1.user/upload（兼容头像上传）未注册")
	}
}
