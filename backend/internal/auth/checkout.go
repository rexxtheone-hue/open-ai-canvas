package auth

import (
	"errors"
	"log"
	"time"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

// CheckoutUser 找到或新开付款邮箱对应的账号，给「先付款、后开账号」的订单用。
// 新账号没有密码，邮箱按已验证记录；付款回来的页面让对方设密码（SetCheckoutPassword），
// 没设的可以用「忘记密码」的邮箱验证码设。
// 不套用注册邮箱的域名白名单：对方已经付款，不能因为邮箱域名把钱卡住。
// 返回的 bool 表示账号是不是这次新开的。
func (s *Service) CheckoutUser(rawEmail string) (*model.User, bool, error) {
	email := NormalizeEmail(rawEmail)
	if err := ValidateEmail(email); err != nil {
		return nil, false, err
	}
	s.locks.registration.Lock()
	defer s.locks.registration.Unlock()
	existing, err := s.repo.UserByCanonicalEmail(email)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}
	username, err := s.availableUsername(email)
	if err != nil {
		return nil, false, err
	}
	now := time.Now()
	user := model.User{
		ID: kernel.NewID(), Username: username, Email: email, EmailVerifiedAt: &now,
		DisplayName: NormalizeDisplayName("", username), Role: model.UserRoleUser, Status: model.UserStatusActive,
		TenantID: s.tenantID(), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.CreateRegisteredUser(&user); err != nil {
		return nil, false, err
	}
	// 注册赠送发不出去不影响入账，下次登录时还会补发。
	if err := s.host.EnsureSignupBonus(user.ID); err != nil {
		log.Printf("checkout signup bonus failed: user=%s error=%v", user.ID, err)
	}
	return &user, true, nil
}

// CheckoutSession 给付款后新开的账号发登录会话。
func (s *Service) CheckoutSession(user *model.User, context LoginContext) (*AuthSessionResult, error) {
	if user == nil || user.Status != model.UserStatusActive {
		return nil, kernel.Forbidden("该账号已被禁用")
	}
	event := NewLoginLog("checkout", "registration", context)
	result, err := s.createAuthSession(user, event)
	if err != nil {
		return nil, s.recordLoginFailure(event, err)
	}
	return result, nil
}

// SetCheckoutPassword 给付款后新开、还没有密码的账号设第一个密码。
func (s *Service) SetCheckoutPassword(user *model.User, password string) error {
	if user == nil || user.Status != model.UserStatusActive {
		return kernel.Forbidden("该账号已被禁用")
	}
	if err := ValidatePassword(password); err != nil {
		return err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return err
	}
	set, err := s.repo.SetUserFirstPassword(user.ID, passwordHash, time.Now())
	if err != nil {
		return err
	}
	if !set {
		return kernel.BadAuthRequest("这个账号已经设过密码，请直接登录")
	}
	return nil
}
