package v2

import (
	"github.com/1Panel-dev/1Panel/agent/app/api/v2/helper"
	"github.com/1Panel-dev/1Panel/platform"
	"github.com/gin-gonic/gin"
)

func (b *BaseApi) HostPlatform(c *gin.Context) {
	helper.SuccessWithData(c, platform.Current())
}
