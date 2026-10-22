package middleware

import (
	"net/http"
	"strings"

	"github.com/1Panel-dev/1Panel/platform"
	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/gin-gonic/gin"
)

// DSM owns the host firewall. Reject its management API before handlers can
// initialize providers or queue tasks. Panel-port synchronization is a no-op.
func PlatformRestrictions() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		if platform.IsDSM() && strings.HasPrefix(p, "/api/v2/hosts/firewall/") && p != "/api/v2/hosts/firewall/port" {
			message := "Host firewall management is unavailable on Synology; manage it in DSM."
			if strings.HasPrefix(c.GetHeader("Accept-Language"), "zh") {
				message = "群晖模式下不接管宿主机防火墙，请在 DSM 中管理。"
			}
			c.AbortWithStatusJSON(http.StatusOK, dto.Response{Code: http.StatusBadRequest, ErrorCode: "PLATFORM_UNSUPPORTED", Message: message})
			return
		}
		c.Next()
	}
}
