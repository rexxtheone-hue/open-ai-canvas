package handler

import (
	"net/http"

	"yingce/backend/internal/model"
	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterShortDramaRoutes 注册 Short Drama Studio 的项目接口。
func RegisterShortDramaRoutes(r *gin.RouterGroup, svc *service.Service) {
	withUser := func(handle func(c *gin.Context, user *model.User)) gin.HandlerFunc {
		return func(c *gin.Context) {
			user, err := currentUser(c, svc)
			if err != nil {
				failService(c, err)
				return
			}
			handle(c, user)
		}
	}
	respond := func(c *gin.Context, value any, err error) {
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, value)
	}

	r.GET("/short-drama/projects", withUser(func(c *gin.Context, user *model.User) {
		items, err := svc.ShortDramaProjects(user.ID)
		respond(c, gin.H{"items": items}, err)
	}))
	r.POST("/short-drama/projects", withUser(func(c *gin.Context, user *model.User) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
		var req service.ShortDramaProjectInput
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.CreateShortDramaProject(user.ID, req)
		respond(c, item, err)
	}))
	r.GET("/short-drama/projects/:id", withUser(func(c *gin.Context, user *model.User) {
		item, err := svc.ShortDramaProjectLive(c.Request.Context(), user, c.Param("id"))
		respond(c, item, err)
	}))
	r.PATCH("/short-drama/projects/:id", withUser(func(c *gin.Context, user *model.User) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
		var req service.ShortDramaProjectInput
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.UpdateShortDramaProject(user.ID, c.Param("id"), req)
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/analyze", withUser(func(c *gin.Context, user *model.User) {
		item, err := svc.StartShortDramaAnalysis(user, c.Param("id"))
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/analyze/stop", withUser(func(c *gin.Context, user *model.User) {
		item, err := svc.StopShortDramaAnalysis(user.ID, c.Param("id"))
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/stop", withUser(func(c *gin.Context, user *model.User) {
		item, err := svc.StopShortDramaWork(user.ID, c.Param("id"))
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/cast", withUser(func(c *gin.Context, user *model.User) {
		item, err := svc.StartShortDramaCast(user, c.Param("id"))
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/cast/act", withUser(func(c *gin.Context, user *model.User) {
		var req service.ShortDramaCastAction
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.ShortDramaCastAct(c.Request.Context(), user, c.Param("id"), req)
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/episodes", withUser(func(c *gin.Context, user *model.User) {
		var req struct {
			Episode int `json:"episode"`
		}
		_ = c.ShouldBindJSON(&req)
		item, err := svc.StartShortDramaEpisodes(user, c.Param("id"), req.Episode)
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/episodes/add", withUser(func(c *gin.Context, user *model.User) {
		var req service.ShortDramaAddEpisodeInput
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.AddShortDramaEpisode(user, c.Param("id"), req)
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/episodes/act", withUser(func(c *gin.Context, user *model.User) {
		var req service.ShortDramaEpisodeAction
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.ShortDramaEpisodeAct(c.Request.Context(), user, c.Param("id"), req)
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/chat", withUser(func(c *gin.Context, user *model.User) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var req service.ShortDramaChatInput
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.ShortDramaChatSend(c.Request.Context(), user, c.Param("id"), req)
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/chat/decide", withUser(func(c *gin.Context, user *model.User) {
		var req struct {
			Action  string `json:"action"`
			Approve bool   `json:"approve"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.ShortDramaChatDecide(c.Request.Context(), user, c.Param("id"), req.Action, req.Approve)
		respond(c, item, err)
	}))
	r.POST("/short-drama/projects/:id/edit", withUser(func(c *gin.Context, user *model.User) {
		var req service.ShortDramaEditInput
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.StartShortDramaEdit(c.Request.Context(), user, c.Param("id"), requestBaseURL(c), req)
		respond(c, item, err)
	}))
	r.DELETE("/short-drama/projects/:id", withUser(func(c *gin.Context, user *model.User) {
		respond(c, gin.H{"deleted": true}, svc.DeleteShortDramaProject(user.ID, c.Param("id")))
	}))
}
