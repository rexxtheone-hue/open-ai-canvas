// 代理公司负责人自己管理员工：按邮箱邀请，对方登录后答应才加入；负责人也可以移除员工。

package app

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"yingce/backend/internal/auth"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

const maxAgencyTeamSize = 100

type AgencyTeam struct {
	Members []repository.AgencyMemberRow `json:"members"`
	Invites []model.AgencyClientInvite   `json:"invites"`
}

func (s *Service) agencyTeam(clientID string) (*AgencyTeam, error) {
	members, err := s.agencyMembers(clientID)
	if err != nil {
		return nil, err
	}
	invites, err := s.repo.AgencyInvites(clientID)
	if err != nil {
		return nil, err
	}
	return &AgencyTeam{Members: members, Invites: invites}, nil
}

func (s *Service) MyAgencyTeam(user *model.User) (*AgencyTeam, error) {
	client, err := s.requireAgencyOwner(user)
	if err != nil {
		return nil, err
	}
	return s.agencyTeam(client.ID)
}

// InviteAgencyStaff 记下邮箱并寄一封通知邮件；不管对方有没有注册都寄同一封，也不说对方属于哪家公司，免得被用来查别人的账号。
func (s *Service) InviteAgencyStaff(user *model.User, email string) (*AgencyTeam, error) {
	client, err := s.requireAgencyOwner(user)
	if err != nil {
		return nil, err
	}
	if client.Status != model.AgencyClientActive {
		return nil, BadAuthRequest(agencyDisabledMessage)
	}
	email = normalizeEmail(email)
	if at := strings.Index(email, "@"); at < 1 || at == len(email)-1 || len(email) > 160 || strings.ContainsAny(email, " \t\r\n") {
		return nil, BadAuthRequest("请填对方注册时用的邮箱")
	}
	team, err := s.agencyTeam(client.ID)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(team.Members, func(item repository.AgencyMemberRow) bool { return normalizeEmail(item.Email) == email }) {
		return nil, BadAuthRequest("这个人已经在公司里")
	}
	if len(team.Members)+len(team.Invites) >= maxAgencyTeamSize {
		return nil, BadAuthRequest("成员和邀请加起来最多 100 个，请先移除不用的")
	}
	if err := s.repo.AddAgencyInvite(&model.AgencyClientInvite{ID: newID(), ClientID: client.ID, Email: email, InvitedBy: user.ID, CreatedAt: time.Now()}); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(team.Invites, func(item model.AgencyClientInvite) bool { return item.Email == email }) {
		go s.sendAgencyInviteEmail(client.Name, email)
	}
	return s.agencyTeam(client.ID)
}

// sendAgencyInviteEmail 寄不出去不影响邀请本身：对方登录后照样能看到邀请。
func (s *Service) sendAgencyInviteEmail(clientName, email string) {
	tenant := s.tenantByID(model.PlatformTenantID)
	err := s.auth.SendNoticeEmail(context.Background(), tenant.ID, email, agencyInviteEmail(clientName, s.tenantLink(tenant, "/studio?invite=1")))
	if err != nil && !errors.Is(err, auth.ErrEmailNotConfigured) {
		log.Printf("agency invite email failed: error=%v", err)
	}
}

func agencyInviteEmail(clientName, link string) auth.EmailContent {
	content := auth.EmailContent{
		Subject:   clientName + " invited you to join their team",
		Preheader: "Sign in with this email address to accept the invitation.",
		Heading:   "You're invited to join " + clientName,
		Intro: []string{
			clientName + " has invited you to join their company account. Once you join, what you create is paid for from the company balance.",
		},
		Body: []string{
			"To accept, sign in with this email address. If you don't have an account yet, sign up with this email address and verify it first. The invitation appears as soon as you're signed in.",
		},
		Notice: "If you weren't expecting this invitation, you can ignore this email. Nothing happens unless you accept.",
	}
	if link != "" {
		content.ButtonText, content.ButtonURL = "Open the invitation", link
	}
	return content
}

func (s *Service) CancelAgencyInvite(user *model.User, inviteID string) (*AgencyTeam, error) {
	client, err := s.requireAgencyOwner(user)
	if err != nil {
		return nil, err
	}
	if err := s.repo.DeleteAgencyInvite(client.ID, inviteID); err != nil {
		return nil, err
	}
	return s.agencyTeam(client.ID)
}

// RemoveMyAgencyStaff 只能移除员工；负责人由平台管理。
func (s *Service) RemoveMyAgencyStaff(user *model.User, memberID string) (*AgencyTeam, error) {
	client, err := s.requireAgencyOwner(user)
	if err != nil {
		return nil, err
	}
	members, err := s.repo.AgencyMembers(client.ID)
	if err != nil {
		return nil, err
	}
	position := slices.IndexFunc(members, func(item repository.AgencyMemberRow) bool { return item.UserID == memberID })
	if position < 0 {
		return nil, NotFound("这个账号不在公司里")
	}
	if members[position].Role != model.AgencyMemberStaff {
		return nil, BadAuthRequest("不能移除公司负责人，请联系客服")
	}
	if _, err := s.repo.RemoveAgencyMember(client.ID, memberID); err != nil {
		return nil, err
	}
	if err := s.appendAdminAudit(user, "agency_client.member.remove", "user", memberID, client.Name+" 负责人移除员工", map[string]any{"clientId": client.ID}); err != nil {
		return nil, err
	}
	return s.agencyTeam(client.ID)
}

// MyAgencyInvites 列出当前账号收到的邀请；已经有公司、管理员和白标网站的账号没有邀请。
func (s *Service) MyAgencyInvites(user *model.User) ([]repository.AgencyInviteRow, error) {
	if user == nil || user.Role != model.UserRoleUser || userTenantID(user) != model.PlatformTenantID || normalizeEmail(user.Email) == "" {
		return []repository.AgencyInviteRow{}, nil
	}
	client, _, err := s.repo.AgencyMembership(user.ID)
	if err != nil {
		return nil, err
	}
	if client != nil {
		return []repository.AgencyInviteRow{}, nil
	}
	return s.repo.AgencyInvitesForEmail(normalizeEmail(user.Email))
}

func (s *Service) AnswerAgencyInvite(user *model.User, inviteID string, accept bool) error {
	invites, err := s.MyAgencyInvites(user)
	if err != nil {
		return err
	}
	position := slices.IndexFunc(invites, func(item repository.AgencyInviteRow) bool { return item.ID == inviteID })
	if position < 0 {
		return NotFound("这个邀请已经失效")
	}
	invite := invites[position]
	if !accept {
		return s.repo.DeleteAgencyInvite(invite.ClientID, invite.ID)
	}
	if user.EmailVerifiedAt == nil {
		return BadAuthRequest("请先在账号设置里验证邮箱，再加入公司")
	}
	now := time.Now()
	accepted, err := s.repo.AcceptAgencyInvite(invite.ID, normalizeEmail(user.Email), &model.AgencyClientMember{UserID: user.ID, ClientID: invite.ClientID, Role: model.AgencyMemberStaff, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		return err
	}
	if !accepted {
		return NotFound("这个邀请已经失效")
	}
	return s.appendAdminAudit(user, "agency_client.member.add", "user", user.ID, invite.ClientName+" 员工接受邀请加入", map[string]any{"clientId": invite.ClientID, "role": model.AgencyMemberStaff})
}
