package helper

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/platform"
	"github.com/gin-gonic/gin"
)

func TestPlatformRestrictionResponse(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	for _, respond := range []func(*gin.Context, error){
		InternalServer,
		func(c *gin.Context, err error) {
			ErrorWithDetail(c, http.StatusInternalServerError, "ErrLocaleOperation", err)
		},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
		c.Request.Header.Set("Accept-Language", "zh-CN")
		respond(c, fmt.Errorf("wrapped: %w", platform.Require(platform.HostSettings)))
		var res dto.Response
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if !c.IsAborted() || w.Code != http.StatusOK || res.Code != http.StatusBadRequest ||
			res.ErrorCode != "PLATFORM_UNSUPPORTED" || !strings.Contains(res.Message, "请在 DSM") {
			t.Fatalf("unexpected platform response: %d %s", w.Code, w.Body.String())
		}
	}
}
