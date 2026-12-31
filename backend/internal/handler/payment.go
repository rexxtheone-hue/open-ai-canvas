package handler

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

const paymentNotificationMaxBytes = 1 << 20

var paymentOrderIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

func RegisterPaymentRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.GET("/payments/providers", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		providers, err := svc.PaymentProviders(user)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"providers": providers})
	})
	r.GET("/payments/products", func(c *gin.Context) {
		user, _ := currentUser(c, svc)
		products, err := svc.TopupProducts(c.Request.Context(), user)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"products": products})
	})
	r.GET("/payments/products/:id", func(c *gin.Context) {
		user, _ := currentUser(c, svc)
		product, err := svc.TopupProductByID(c.Request.Context(), user, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"product": product})
	})
	r.POST("/payments/orders", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "payment-order:"+user.ID, 20, time.Hour) {
			return
		}
		var request service.CreatePaymentOrderRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		order, err := svc.CreatePaymentOrder(c.Request.Context(), user, request)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"order": order})
	})
	// 游客下单（先付款、后开账号）：不用登录，凭浏览器自己生成的凭证查订单。
	r.POST("/payments/guest/orders", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		// 手机网络常常很多人共用一个出口 IP，限得太紧会挡住真正要付款的人。
		if !enforceRateLimit(c, "payment-guest-order:"+c.ClientIP(), 30, time.Hour) {
			return
		}
		var request service.CreateGuestPaymentOrderRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		order, err := svc.CreateGuestPaymentOrder(c.Request.Context(), request)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"order": order})
	})
	r.POST("/payments/guest/orders/:id/claim", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		// 付款回来的页面每 2.5 秒问一次，最多问 3 分钟；按「订单 + IP」限，不同买家互不影响。
		if !enforceRateLimit(c, "payment-guest-claim:"+c.Param("id")+":"+c.ClientIP(), 240, time.Hour) {
			return
		}
		var request struct {
			GuestToken string `json:"guestToken"`
		}
		if err := c.ShouldBindJSON(&request); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		claim, err := svc.ClaimGuestPaymentOrder(c.Request.Context(), c.Param("id"), request.GuestToken, loginRequestContext(c))
		if err != nil {
			failService(c, err)
			return
		}
		if claim.Session != nil {
			setSessionCookie(c, claim.Session.Session, claim.Session.MaxAgeSecs)
		}
		ok(c, gin.H{"claim": claim})
	})
	r.POST("/payments/guest/orders/:id/password", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		if !enforceRateLimit(c, "payment-guest-password:"+c.Param("id")+":"+c.ClientIP(), 20, time.Hour) {
			return
		}
		var request struct {
			GuestToken string `json:"guestToken"`
			Password   string `json:"password"`
		}
		if err := c.ShouldBindJSON(&request); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		if err := svc.SetGuestPaymentPassword(c.Request.Context(), c.Param("id"), request.GuestToken, request.Password); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"set": true})
	})
	r.GET("/payments/orders/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		order, err := svc.PaymentOrder(user, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"order": order})
	})
	r.POST("/payments/orders/:id/query", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "payment-query:"+user.ID+":"+c.Param("id"), 30, time.Minute) {
			return
		}
		order, err := svc.QueryPaymentOrder(c.Request.Context(), user, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"order": order})
	})
	r.POST("/payments/orders/:id/close", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "payment-close:"+user.ID+":"+c.Param("id"), 10, time.Minute) {
			return
		}
		order, err := svc.ClosePaymentOrder(c.Request.Context(), user, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"order": order})
	})
	r.GET("/payments/orders/:id/checkout", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		target, err := svc.PaymentCheckout(user, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		c.Redirect(http.StatusFound, target)
	})
	r.POST("/payments/orders/:id/checkout/refresh", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "payment-checkout-refresh:"+user.ID+":"+c.Param("id"), 5, time.Hour) {
			return
		}
		order, err := svc.RefreshPaymentCheckout(c.Request.Context(), user, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"order": order})
	})

	// Provider callbacks are intentionally unauthenticated at the application
	// layer. Authenticity is established by the pinned provider config and raw
	// request signature before any durable event is accepted.
	notifyHandler := func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, paymentNotificationMaxBytes)
		rawBody, err := io.ReadAll(c.Request.Body)
		if err != nil {
			writePaymentNotificationFailure(c, svc, c.Param("providerId"), http.StatusBadRequest)
			return
		}
		if len(rawBody) == 0 && c.Request.URL.RawQuery != "" {
			rawBody = []byte(c.Request.URL.RawQuery)
		}
		err = svc.AcceptPaymentNotification(c.Request.Context(), c.Param("providerId"), c.Param("configId"), c.Request.Header.Clone(), rawBody)
		if err != nil {
			status := http.StatusInternalServerError
			var appErr *service.AppError
			if errors.As(err, &appErr) && appErr.Status < http.StatusInternalServerError {
				status = http.StatusBadRequest
			}
			writePaymentNotificationFailure(c, svc, c.Param("providerId"), status)
			return
		}
		status, contentType, body := svc.PaymentNotificationResponse(c.Param("providerId"), true)
		if body != "" {
			c.Data(status, contentType, []byte(body))
			return
		}
		c.Status(status)
	}

	r.POST("/payments/notify/:providerId/:configId", notifyHandler)
	r.GET("/payments/notify/:providerId/:configId", notifyHandler)
	r.GET("/payments/return/:providerId", func(c *gin.Context) {
		orderID := strings.ToLower(strings.TrimSpace(c.Query("orderId")))
		if !paymentOrderIDPattern.MatchString(orderID) {
			c.Redirect(http.StatusFound, "/wallet?payment=invalid")
			return
		}
		if c.Query("guest") == "1" {
			// 游客订单没有登录态，回到课程页，由页面凭本地凭证查订单并登录新账号。
			c.Redirect(http.StatusFound, "/course?paidOrder="+url.QueryEscape(orderID))
			return
		}
		c.Redirect(http.StatusFound, "/wallet?paymentOrder="+url.QueryEscape(orderID))
	})

	admin := r.Group("/admin/payments")
	registerPaymentExportRoutes(admin, svc)
	admin.GET("/providers", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		providers, err := svc.AdminPaymentProviders(user)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"providers": providers})
	})
	admin.PUT("/providers/:id/config", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		var request service.UpdatePaymentProviderConfigRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		provider, err := svc.UpdatePaymentProviderConfig(user, c.Param("id"), request)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"provider": provider})
	})
	admin.GET("/products", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		products, err := svc.AdminTopupProducts(user)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"products": products})
	})
	admin.POST("/products", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		var request service.TopupProductRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		product, err := svc.CreateTopupProduct(user, request)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"product": product})
	})
	admin.PUT("/products/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		var request service.TopupProductRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		product, err := svc.UpdateTopupProduct(user, c.Param("id"), request)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"product": product})
	})
	admin.GET("/orders", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		page, limit, err := parsePaginationQuery(c, 30)
		if err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		result, err := svc.AdminPaymentOrderPage(user, paymentOrderQuery(c), page, limit)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, result)
	})
	admin.POST("/orders/:id/query", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		order, err := svc.AdminQueryPaymentOrder(c.Request.Context(), user, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"order": order})
	})
	admin.POST("/orders/:id/close", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		order, err := svc.AdminClosePaymentOrder(c.Request.Context(), user, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"order": order})
	})
	admin.POST("/reconciliations", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		var request service.RunPaymentReconciliationRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		run, err := svc.RunPaymentReconciliation(c.Request.Context(), user, request)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"run": run})
	})
	admin.GET("/reconciliations", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		page, limit, err := parsePaginationQuery(c, 30)
		if err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		result, err := svc.AdminPaymentReconciliationPage(user, paymentReconciliationQuery(c), page, limit)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, result)
	})
	admin.GET("/reconciliations/:id/items", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		page, limit, err := parsePaginationQuery(c, 50)
		if err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		result, err := svc.AdminPaymentReconciliationItems(user, c.Param("id"), c.Query("result"), page, limit)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, result)
	})
}

func writePaymentNotificationFailure(c *gin.Context, svc *service.Service, providerID string, status int) {
	responseStatus, contentType, body := svc.PaymentNotificationFailureResponse(providerID, status)
	if body != "" {
		c.Data(responseStatus, contentType, []byte(body))
		return
	}
	c.JSON(responseStatus, gin.H{"code": "FAIL", "message": http.StatusText(responseStatus)})
}
