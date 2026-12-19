package handler

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterAgencyClientRoutes 注册代理公司（马币钱包）接口：/admin/agency-clients/* 给平台管理员，/agency-client/* 给公司成员自己。
func RegisterAgencyClientRoutes(r *gin.RouterGroup, svc *service.Service) {
	withUser := func(handle func(c *gin.Context, user *model.User) (any, error)) gin.HandlerFunc {
		return func(c *gin.Context) {
			user, err := currentUser(c, svc)
			if err != nil {
				failService(c, err)
				return
			}
			result, err := handle(c, user)
			if err != nil {
				failService(c, err)
				return
			}
			if !c.Writer.Written() {
				ok(c, result)
			}
		}
	}
	bind := func(c *gin.Context, target any, limit int64) error {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		if err := c.ShouldBindJSON(target); err != nil {
			return service.BadAuthRequest("请求内容格式错误")
		}
		return nil
	}
	sendCSV := func(c *gin.Context, statement *service.AgencyStatement) (any, error) {
		content, err := service.AgencyStatementCSV(statement)
		if err != nil {
			return nil, err
		}
		name := url.PathEscape(strings.ReplaceAll(statement.ClientName, "/", "-") + "-" + statement.Month + ".csv")
		c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+name)
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "text/csv; charset=utf-8", content)
		return nil, nil
	}

	r.GET("/admin/agency-clients", withUser(func(c *gin.Context, user *model.User) (any, error) {
		items, err := svc.AdminAgencyClients(user)
		return gin.H{"clients": items}, err
	}))
	r.POST("/admin/agency-clients", withUser(func(c *gin.Context, user *model.User) (any, error) {
		var req service.AgencyClientRequest
		if err := bind(c, &req, 16<<10); err != nil {
			return nil, err
		}
		client, err := svc.AdminCreateAgencyClient(user, req)
		return gin.H{"client": client}, err
	}))
	r.PUT("/admin/agency-clients/:id", withUser(func(c *gin.Context, user *model.User) (any, error) {
		var req service.AgencyClientRequest
		if err := bind(c, &req, 16<<10); err != nil {
			return nil, err
		}
		client, err := svc.AdminUpdateAgencyClient(user, c.Param("id"), req)
		return gin.H{"client": client}, err
	}))
	r.POST("/admin/agency-clients/:id/topups", withUser(func(c *gin.Context, user *model.User) (any, error) {
		var req service.AgencyTopupRequest
		if err := bind(c, &req, 16<<10); err != nil {
			return nil, err
		}
		client, err := svc.AdminAgencyTopup(user, c.Param("id"), req)
		return gin.H{"client": client}, err
	}))
	r.GET("/admin/agency-clients/:id/ledger", withUser(func(c *gin.Context, user *model.User) (any, error) {
		page, limit, err := parsePaginationQuery(c, 30)
		if err != nil {
			return nil, service.BadAuthRequest(err.Error())
		}
		return svc.AdminAgencyLedger(user, c.Param("id"), page, limit)
	}))
	r.GET("/admin/agency-clients/:id/prices", withUser(func(c *gin.Context, user *model.User) (any, error) {
		models, err := svc.AdminAgencyPrices(user, c.Param("id"))
		return gin.H{"models": models}, err
	}))
	r.PUT("/admin/agency-clients/:id/prices", withUser(func(c *gin.Context, user *model.User) (any, error) {
		var req struct {
			Items []model.AgencyClientPrice `json:"items"`
		}
		if err := bind(c, &req, 512<<10); err != nil {
			return nil, err
		}
		return gin.H{"ok": true}, svc.AdminSaveAgencyPrices(user, c.Param("id"), req.Items)
	}))
	r.PUT("/admin/agency-price-references", withUser(func(c *gin.Context, user *model.User) (any, error) {
		var req model.AgencyPriceReference
		if err := bind(c, &req, 16<<10); err != nil {
			return nil, err
		}
		ids, err := svc.AdminSaveAgencyReference(user, req)
		return gin.H{"channelModelIds": ids}, err
	}))
	r.POST("/admin/agency-clients/:id/members", withUser(func(c *gin.Context, user *model.User) (any, error) {
		var req service.AgencyMemberRequest
		if err := bind(c, &req, 16<<10); err != nil {
			return nil, err
		}
		members, err := svc.AdminAddAgencyMember(user, c.Param("id"), req)
		return gin.H{"members": members}, err
	}))
	r.PUT("/admin/agency-clients/:id/members/:userId", withUser(func(c *gin.Context, user *model.User) (any, error) {
		var req service.AgencyMemberRequest
		if err := bind(c, &req, 16<<10); err != nil {
			return nil, err
		}
		members, err := svc.AdminUpdateAgencyMember(user, c.Param("id"), c.Param("userId"), req)
		return gin.H{"members": members}, err
	}))
	r.DELETE("/admin/agency-clients/:id/members/:userId", withUser(func(c *gin.Context, user *model.User) (any, error) {
		members, err := svc.AdminRemoveAgencyMember(user, c.Param("id"), c.Param("userId"))
		return gin.H{"members": members}, err
	}))
	r.GET("/admin/agency-clients/:id/statement", withUser(func(c *gin.Context, user *model.User) (any, error) {
		return svc.AdminAgencyStatement(user, c.Param("id"), c.Query("month"))
	}))
	r.GET("/admin/agency-clients/:id/statement.csv", withUser(func(c *gin.Context, user *model.User) (any, error) {
		statement, err := svc.AdminAgencyStatement(user, c.Param("id"), c.Query("month"))
		if err != nil {
			return nil, err
		}
		return sendCSV(c, statement)
	}))

	r.GET("/agency-client/statement", withUser(func(c *gin.Context, user *model.User) (any, error) {
		return svc.MyAgencyStatement(user, c.Query("month"))
	}))
	r.GET("/agency-client/statement.csv", withUser(func(c *gin.Context, user *model.User) (any, error) {
		statement, err := svc.MyAgencyStatement(user, c.Query("month"))
		if err != nil {
			return nil, err
		}
		return sendCSV(c, statement)
	}))
	r.POST("/agency-client/topup-orders", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "payment-order:"+user.ID, 20, time.Hour) {
			return
		}
		var req service.AgencyTopupOrderRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		order, err := svc.CreateAgencyTopupOrder(c.Request.Context(), user, req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"order": order})
	})
	r.GET("/agency-client/members", withUser(func(c *gin.Context, user *model.User) (any, error) {
		return svc.MyAgencyTeam(user)
	}))
	r.PUT("/agency-client/members/:userId/limit", withUser(func(c *gin.Context, user *model.User) (any, error) {
		var req struct {
			MonthlyLimitMicrocredits int64 `json:"monthlyLimitMicrocredits"`
		}
		if err := bind(c, &req, 4<<10); err != nil {
			return nil, err
		}
		return svc.SetMyAgencyMemberLimit(user, c.Param("userId"), req.MonthlyLimitMicrocredits)
	}))
	r.DELETE("/agency-client/members/:userId", withUser(func(c *gin.Context, user *model.User) (any, error) {
		return svc.RemoveMyAgencyStaff(user, c.Param("userId"))
	}))
	r.POST("/agency-client/invites", withUser(func(c *gin.Context, user *model.User) (any, error) {
		var req struct {
			Email string `json:"email"`
		}
		if err := bind(c, &req, 4<<10); err != nil {
			return nil, err
		}
		return svc.InviteAgencyStaff(user, req.Email)
	}))
	r.DELETE("/agency-client/invites/:id", withUser(func(c *gin.Context, user *model.User) (any, error) {
		return svc.CancelAgencyInvite(user, c.Param("id"))
	}))
	r.GET("/agency-invites", withUser(func(_ *gin.Context, user *model.User) (any, error) {
		invites, err := svc.MyAgencyInvites(user)
		return gin.H{"invites": invites}, err
	}))
	r.POST("/agency-invites/:id/accept", withUser(func(c *gin.Context, user *model.User) (any, error) {
		return gin.H{"ok": true}, svc.AnswerAgencyInvite(user, c.Param("id"), true)
	}))
	r.POST("/agency-invites/:id/decline", withUser(func(c *gin.Context, user *model.User) (any, error) {
		return gin.H{"ok": true}, svc.AnswerAgencyInvite(user, c.Param("id"), false)
	}))
}
