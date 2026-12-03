package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"

	"github.com/gin-gonic/gin"
)

// RegisterStatusRoutes 注册公开服务状态页路由（无需登录）。
//
// 复用渠道监控用户只读 handler：关闭 channel_monitor 时返回空列表。
// 不加 BackendModeUserGuard，避免后端模式下匿名状态页被拦。
func RegisterStatusRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	status := v1.Group("/status")
	status.Use(panelRateLimiter.PublicIP())
	{
		status.GET("/services", h.ChannelMonitor.List)
		status.GET("/services/:id", h.ChannelMonitor.GetStatus)
	}
}
