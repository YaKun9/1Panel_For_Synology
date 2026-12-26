package middleware

import (
	"net/http"
	"strings"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/platform"
	"github.com/gin-gonic/gin"
)

// AbortPlatformUnsupported returns the standard response for disabled platform features.
func AbortPlatformUnsupported(c *gin.Context, messageEN, messageZH string) {
	message := messageEN
	if strings.HasPrefix(c.GetHeader("Accept-Language"), "zh") {
		message = messageZH
	}
	c.AbortWithStatusJSON(http.StatusOK, dto.Response{Code: http.StatusBadRequest, ErrorCode: "PLATFORM_UNSUPPORTED", Message: message})
}

// Reject management requests before handlers can initialize providers or queue
// tasks. Panel-port synchronization is a no-op on DSM.
func PlatformRestrictions() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		switch {
		case strings.HasPrefix(p, "/api/v2/hosts/firewall/") && p != "/api/v2/hosts/firewall/port" && platform.IsDSM():
			AbortPlatformUnsupported(c, "Host firewall management is unavailable on Synology; manage it in DSM.", "群晖模式下不接管宿主机防火墙，请在 DSM 中管理。")
		case strings.HasPrefix(p, "/api/v2/toolbox/fail2ban/") && platform.IsDSM():
			AbortPlatformUnsupported(c, "Fail2Ban management is unavailable on Synology.", "群晖模式下不支持管理 Fail2Ban。")
		default:
			c.Next()
		}
	}
}
