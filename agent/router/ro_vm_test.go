package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestDSMRejectsVMRoutes(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	r := gin.New()
	(&VMRouter{}).InitRouter(r.Group("/api/v2"))

	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/v2/vms"},
		{http.MethodPost, "/api/v2/vms/networks"},
		{http.MethodPost, "/api/v2/vms/storages"},
		{http.MethodGet, "/api/v2/vms/console/ws"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "PLATFORM_UNSUPPORTED") {
			t.Errorf("%s %s: got %d %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}
