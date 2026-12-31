package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/auth"
	"yingce/backend/internal/model"
	"yingce/backend/internal/service"
)

func TestGuestPaymentClaimSignsInOnceWithoutAnAccount(t *testing.T) {
	f := newSweepFixture(t)
	token := strings.Repeat("a", 64)
	now := time.Now()
	if err := f.db.Create(&model.User{ID: "guest-buyer", Username: "guest_buyer", Email: "guest.buyer@example.com", EmailVerifiedAt: &now, Role: model.UserRoleUser, Status: model.UserStatusActive, TenantID: model.PlatformTenantID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&model.PaymentOrder{ID: "guest-order", TenantID: model.PlatformTenantID, UserID: "guest-buyer", IdempotencyKey: "guest-key", MerchantOrderNo: "guest-merchant",
		ProductID: "course-599", ProductName: "实战课", ProviderID: "stripe-checkout", AmountFen: 59_900, Currency: "MYR", CreditsMicrocredits: 29_900_000_000,
		Status: model.PaymentOrderCredited, CreditedAt: &now, ExpiresAt: now.Add(time.Hour),
		GuestTokenHash: auth.HashToken(token), PayerEmail: "guest.buyer@example.com", GuestAccountCreated: true}).Error; err != nil {
		t.Fatal(err)
	}
	claim := func(host, guestToken string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/payments/guest/orders/guest-order/claim", strings.NewReader(`{"guestToken":"`+guestToken+`"}`))
		r.Host = host
		r.RemoteAddr = "203.0.113.9:1234"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.router.ServeHTTP(w, r)
		return w
	}
	sessionCookie := func(w *httptest.ResponseRecorder) string {
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == service.SessionCookieName {
				return cookie.Value
			}
		}
		return ""
	}

	// 凭证不对、或者换一个站点来问，都当作订单不存在。
	if w := claim(platformHost, strings.Repeat("b", 64)); w.Code != http.StatusNotFound || sessionCookie(w) != "" {
		t.Fatalf("a wrong token must not find the order: %d %s", w.Code, w.Body.String())
	}
	if w := claim(agencyAHost, token); w.Code != http.StatusNotFound || sessionCookie(w) != "" {
		t.Fatalf("another tenant's site must not find the order: %d %s", w.Code, w.Body.String())
	}

	first := claim(platformHost, token)
	cookie := sessionCookie(first)
	if first.Code != http.StatusOK || cookie == "" || !strings.Contains(first.Body.String(), `"signedIn":true`) || !strings.Contains(first.Body.String(), "guest.buyer@example.com") {
		t.Fatalf("the paying browser must be signed in without an account: %d %s", first.Code, first.Body.String())
	}
	if strings.Contains(first.Body.String(), strings.SplitN(cookie, ".", 2)[0]) {
		t.Fatalf("the session must only travel in the cookie: %s", first.Body.String())
	}
	me := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	me.Host = platformHost
	me.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: cookie})
	meResponse := httptest.NewRecorder()
	f.router.ServeHTTP(meResponse, me)
	if meResponse.Code != http.StatusOK || !strings.Contains(meResponse.Body.String(), "guest.buyer@example.com") {
		t.Fatalf("the cookie must open the new account: %d %s", meResponse.Code, meResponse.Body.String())
	}

	// 新账号没有密码：同一个凭证设第一个密码，之后用邮箱和密码就能登录。
	if result := f.do(http.MethodPost, platformHost, "", "/api/payments/guest/orders/guest-order/password", []byte(`{"guestToken":"`+strings.Repeat("b", 64)+`","password":"first-password"}`)); result.code != http.StatusNotFound {
		t.Fatalf("a wrong token must not set a password: %d %s", result.code, result.body)
	}
	if result := f.do(http.MethodPost, platformHost, "", "/api/payments/guest/orders/guest-order/password", []byte(`{"guestToken":"`+token+`","password":"first-password"}`)); result.code != http.StatusOK {
		t.Fatalf("the paying browser must be able to set the first password: %d %s", result.code, result.body)
	}
	if result := f.do(http.MethodPost, platformHost, "", "/api/auth/login", []byte(`{"username":"guest.buyer@example.com","password":"first-password"}`)); result.code != http.StatusOK {
		t.Fatalf("the new password must log in: %d %s", result.code, result.body)
	}

	second := claim(platformHost, token)
	if second.Code != http.StatusOK || sessionCookie(second) != "" || !strings.Contains(second.Body.String(), `"signedIn":false`) {
		t.Fatalf("the token must sign in only once: %d %s", second.Code, second.Body.String())
	}
}
