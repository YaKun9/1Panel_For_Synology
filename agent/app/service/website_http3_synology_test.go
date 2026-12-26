package service

import (
	"slices"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/dto/request"
	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/constant"
	"github.com/1Panel-dev/1Panel/agent/utils/nginx/components"
	"github.com/1Panel-dev/1Panel/platform"
)

func TestSynologyHTTP3AltSvc(t *testing.T) {
	external := 8443
	for _, tc := range []struct {
		name, profile, mode string
		redirect            *int
		want                string
	}{
		{"direct", "synology", constant.HTTPSOnly, nil, "$server_port"},
		{"external", "synology", constant.HTTPToHTTPS, &external, "8443"},
		{"inactive redirect", "synology", constant.HTTPAlso, &external, "$server_port"},
		{"linux", "linux", constant.HTTPToHTTPS, &external, "443"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ONEPANEL_PLATFORM", tc.profile)
			if tc.profile == "linux" && platform.IsDSM() {
				t.Skip("native DSM cannot switch to Linux")
			}
			req := request.WebsiteHTTPSOp{Enable: true, Http3: true, HttpConfig: tc.mode, HTTPSRedirectPort: tc.redirect}
			server := &components.Server{}
			plan := websiteTLSPlan{httpsPorts: []int{10443}}
			if err := applyWebsiteSSLConfig(server, model.Website{Alias: "example"}, plan, req); err != nil {
				t.Fatal(err)
			}
			want := []string{"Alt-Svc", `'h3=":` + tc.want + `"; ma=2592000'`}
			headers := server.FindDirectives("add_header")
			if !slices.ContainsFunc(headers, func(d components.IDirective) bool { return slices.Equal(d.GetParameters(), want) }) {
				t.Fatalf("missing server header %v in %v", want, headers)
			}
			location := &components.Location{}
			location.UpdateDirective("add_header", []string{"Alt-Svc", `'h3=":443"; ma=2592000'`})
			updateProxyHTTP3Header(location, req)
			headers = location.FindDirectives("add_header")
			if len(headers) != 1 || !slices.Equal(headers[0].GetParameters(), want) {
				t.Fatalf("expected one proxy header %v, got %v", want, headers)
			}
			req.Http3 = false
			updateProxyHTTP3Header(location, req)
			if len(location.FindDirectives("add_header")) != 0 {
				t.Fatal("stale proxy Alt-Svc after disabling HTTP/3")
			}
		})
	}
}
