package repository

import (
	"errors"

	"yingce/backend/internal/emailidentity"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

// canonicalEmailExpr 是把 users.email 换算成等价邮箱（Gmail 忽略点和 + 后缀）的 SQL 表达式。
func (r *Repository) canonicalEmailExpr() string {
	value := "lower(trim(email))"
	local := "split_part(" + value + ",'@',1)"
	if r.Dialect() == "sqlite" {
		local = "substr(" + value + ",1,instr(" + value + ",'@')-1)"
	}
	untagged := "split_part(" + local + ",'+',1)"
	if r.Dialect() == "sqlite" {
		untagged = "CASE WHEN instr(" + local + ",'+') > 0 THEN substr(" + local + ",1,instr(" + local + ",'+')-1) ELSE " + local + " END"
	}
	return "CASE WHEN " + value + " LIKE '%@gmail.com' OR " + value + " LIKE '%@googlemail.com' THEN replace((" + untagged + "),'.','') || '@gmail.com' ELSE " + value + " END"
}

// UserByCanonicalEmail 按和 CheckEmailAvailable 相同的等价规则找账号：这里找不到，这个邮箱就一定能注册。
// 先找写法完全一样的；同一个等价邮箱有多个旧账号时取最早的。
func (r *Repository) UserByCanonicalEmail(email string) (*model.User, error) {
	if user, err := r.UserByEmail(email); err == nil {
		return user, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	var user model.User
	if err := r.tenantScope(r.db.Where("email <> '' AND ("+r.canonicalEmailExpr()+") = ?", emailidentity.Canonical(email))).Order("created_at asc").First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// CheckEmailAvailable compares legacy rows without rewriting their login address.
func (r *Repository) CheckEmailAvailable(email, ownID string) error {
	if email == "" {
		return nil
	}
	var count int64
	if err := r.tenantScope(r.db.Model(&model.User{})).Where("id <> ? AND ("+r.canonicalEmailExpr()+") = ?", ownID, emailidentity.Canonical(email)).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return kernel.BadAuthRequest("邮箱已被注册")
	}
	return nil
}

// All public registration paths lock before checking and writing, including
// registrations using different verification codes on different instances.
// 同一邮箱在不同租户可以各注册一次，所以锁的键带上租户。
func (r *Repository) lockRegistrationEmail(tx *gorm.DB, email string) error {
	key := "registration-email:" + emailidentity.Canonical(email)
	if r.tenantID != "" {
		key = "registration-email:" + r.tenantID + ":" + emailidentity.Canonical(email)
	}
	if tx.Dialector.Name() == "postgres" {
		return tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?)::bigint)", key).Error
	}
	if tx.Dialector.Name() == "sqlite" {
		return tx.Exec("UPDATE users SET updated_at = updated_at WHERE 1 = 0").Error
	}
	return gorm.ErrInvalidData
}

func (r *Repository) CreateRegisteredUser(user *model.User) error {
	r.stampTenant(user)
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := r.lockRegistrationEmail(tx, user.Email); err != nil {
			return err
		}
		if err := r.withDB(tx).CheckEmailAvailable(user.Email, ""); err != nil {
			return err
		}
		return tx.Create(user).Error
	})
}
