package helper

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1Panel-dev/1Panel/platform"
	"github.com/gin-gonic/gin"
)

func TestPlatformUpgradeResponse(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Request.Header.Set("Accept-Language", "zh")
	InternalServer(c, platform.Require(platform.PanelUpdate))
	var res struct {
		Code      int
		ErrorCode string
		Message   string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !c.IsAborted() || w.Code != http.StatusOK || res.Code != http.StatusBadRequest ||
		res.ErrorCode != "PLATFORM_UNSUPPORTED" || !strings.Contains(res.Message, "群晖专用版本") {
		t.Fatalf("unexpected upgrade response: %d %s", w.Code, w.Body.String())
	}
}
