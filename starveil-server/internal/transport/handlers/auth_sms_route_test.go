package handlers

import (
	"net/http"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/transport"
)

// TestAuthSmsAndFindpassAcceptPost 新客户端把手机号与口令放在 POST 表单，不再进 URL query；
// GET 路由继续保留给已安装的旧版本客户端。
func TestAuthSmsAndFindpassAcceptPost(t *testing.T) {
	d := transport.NewDispatcher()
	(&Account{}).RegisterAuthExtra(d)

	for _, action := range []string{"registerSms", "findpasssms", "findpass"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if _, ok := d.Lookup(method, "v1.auth", action); !ok {
				t.Fatalf("%s v1.auth/%s 未注册", method, action)
			}
		}
	}
}
