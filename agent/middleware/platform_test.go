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
		method, path string
		blocked      bool
	}{
		{http.MethodPost, "/api/v2/hosts/firewall/settings/operate", true},
		{http.MethodPost, "/api/v2/hosts/firewall/docker/operate", true},
		{http.MethodPost, "/api/v2/hosts/firewall/forward/operate", true},
		{http.MethodPost, "/api/v2/hosts/firewall/rules", true},
		{http.MethodPost, "/api/v2/hosts/firewall/port", false},
		{http.MethodGet, "/api/v2/toolbox/fail2ban/base", true},
		{http.MethodGet, "/api/v2/toolbox/fail2ban/load/conf", true},
		{http.MethodPost, "/api/v2/toolbox/fail2ban/operate", true},
		{http.MethodPost, "/api/v2/toolbox/fail2ban/operate/sshd", true},
		{http.MethodPost, "/api/v2/toolbox/fail2ban/search", true},
		{http.MethodPost, "/api/v2/toolbox/fail2ban/update", true},
		{http.MethodPost, "/api/v2/toolbox/fail2ban/update/byconf", true},
		{http.MethodPost, "/api/v2/toolbox/network/check", false},
		{http.MethodPost, "/api/v2/containers/operate", false},
		{http.MethodPost, "/api/v2/containers/compose", false},
		{http.MethodPost, "/api/v2/settings/update", false},
		{http.MethodGet, "/api/v2/hosts/platform", false},
		{http.MethodGet, "/api/v2/hosts/terminal/local", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := gin.New()
			r.Use(PlatformRestrictions())
			called := false
			r.Handle(tc.method, tc.path, func(c *gin.Context) { called = true; c.Status(http.StatusNoContent) })
			w := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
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
