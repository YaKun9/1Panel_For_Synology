package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestDSMFirewallRoutesBlockedButContainersAndPanelRemainAccessible(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		path    string
		blocked bool
	}{
		{"/api/v2/hosts/firewall/settings/operate", true},
		{"/api/v2/hosts/firewall/docker/operate", true},
		{"/api/v2/hosts/firewall/forward/operate", true},
		{"/api/v2/hosts/firewall/rules", true},
		{"/api/v2/hosts/firewall/port", false},
		{"/api/v2/containers/operate", false},
		{"/api/v2/containers/compose", false},
		{"/api/v2/settings/update", false},
		{"/api/v2/hosts/platform", false},
		{"/api/v2/hosts/terminal/local", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := gin.New()
			r.Use(PlatformRestrictions())
			called := false
			r.POST(tc.path, func(c *gin.Context) { called = true; c.Status(http.StatusNoContent) })
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tc.path, nil)
			req.Header.Set("Accept-Language", "zh")
			r.ServeHTTP(w, req)
			if called == tc.blocked {
				t.Fatalf("unexpected handler execution: %v", called)
			}
			if tc.blocked && !strings.Contains(w.Body.String(), "PLATFORM_UNSUPPORTED") {
				t.Fatal(w.Body.String())
			}
		})
	}
}
