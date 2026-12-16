package handler

import (
	"errors"
	"net/http"

	"yingce/backend/internal/model"
	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterModelCatalogRoutes 注册统一模型目录路由。
// 目录与报价是公开展示信息：访客也能浏览工具、选择模型并看到价格，生成时才需要登录。
func RegisterModelCatalogRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.POST("/model-catalog/quote", func(c *gin.Context) {
		var req service.ChannelModelQuoteRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, errors.New("模型报价请求格式错误"))
			return
		}
		req.TenantID, req.ViewerID = requestTenant(c).ID, viewerID(c, svc)
		quote, err := svc.QuoteChannelModel(req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"quote": quote})
	})
	r.GET("/model-catalog", func(c *gin.Context) {
		catalog, err := svc.ModelCatalogForViewer(requestTenant(c).ID, nil, viewerIsAdmin(c, svc), viewerID(c, svc))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, catalog)
	})

	r.POST("/model-catalog/available", func(c *gin.Context) {
		var intent service.ModelRequestIntent
		if err := c.ShouldBindJSON(&intent); err != nil {
			fail(c, http.StatusBadRequest, errors.New("模型能力请求格式错误"))
			return
		}
		catalog, err := svc.ModelCatalogForViewer(requestTenant(c).ID, &intent, viewerIsAdmin(c, svc), viewerID(c, svc))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, catalog)
	})

}

func viewerID(c *gin.Context, svc *service.Service) string {
	if user, err := currentUser(c, svc); err == nil {
		return user.ID
	}
	return ""
}

func viewerIsAdmin(c *gin.Context, svc *service.Service) bool {
	user, err := currentUser(c, svc)
	return err == nil && user.Role == model.UserRoleAdmin
}
