package app

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"yingce/backend/internal/assets"
	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

// 实战课视频：介绍视频登录后都能看，10 堂课只有买了课程的人能看。公司（Agency）账户没有课程。
// 视频沿用工具封面的表（StudioToolCover），栏位编号以 course-video- 开头，不进公开的封面列表。
const (
	courseVideoSlotPrefix = "course-video-"
	courseIntroSlot       = "intro"
	courseLessonCount     = 10
	// 播放地址的有效期：够看完一堂课，过期后重新打开页面会换新的。
	courseVideoTTL = 6 * time.Hour
	// 管理员要上传整堂课的视频，单个文件放宽到 2 GB；其他人按运行策略。
	adminResourceUploadMB = 2048
)

type CourseLessonView struct {
	Number int `json:"number"`
	// URL 只在买了课程、这堂课的视频也已上传时才有。
	URL        string `json:"url,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
}

type CourseView struct {
	Owned    bool               `json:"owned"`
	IntroURL string             `json:"introUrl,omitempty"`
	Lessons  []CourseLessonView `json:"lessons"`
}

type CourseVideoSlot struct {
	Slot       string     `json:"slot"`
	ResourceID string     `json:"resourceId,omitempty"`
	URL        string     `json:"url,omitempty"`
	Size       int64      `json:"size,omitempty"`
	DurationMs int64      `json:"durationMs,omitempty"`
	UpdatedAt  *time.Time `json:"updatedAt,omitempty"`
}

func courseVideoSlots() []string {
	slots := []string{courseIntroSlot}
	for number := 1; number <= courseLessonCount; number++ {
		slots = append(slots, strconv.Itoa(number))
	}
	return slots
}

func isCourseVideoCover(toolID string) bool {
	return strings.HasPrefix(toolID, courseVideoSlotPrefix)
}

// courseVideos 返回 栏位 → 已上传的视频资源。
func (s *Service) courseVideos() (map[string]*model.Resource, map[string]time.Time, error) {
	covers, err := s.repo.StudioToolCovers()
	if err != nil {
		return nil, nil, err
	}
	videos, updated := map[string]*model.Resource{}, map[string]time.Time{}
	for _, cover := range covers {
		if !isCourseVideoCover(cover.ToolID) {
			continue
		}
		resource, err := s.repo.Resource(cover.ResourceID)
		if err != nil || resource == nil {
			continue
		}
		slot := strings.TrimPrefix(cover.ToolID, courseVideoSlotPrefix)
		videos[slot], updated[slot] = resource, cover.UpdatedAt
	}
	return videos, updated, nil
}

func (s *Service) courseVideoURL(resource *model.Resource) (string, error) {
	return s.signedResourceAccessURL(resource, assets.VariantOriginal, time.Now().Add(courseVideoTTL), false)
}

// Course 给 Studio 的「实战课」页：没买的人只拿到介绍视频，买了的人拿到每堂课的播放地址。
func (s *Service) Course(user *model.User) (*CourseView, error) {
	if user == nil {
		return nil, Unauthorized("请先登录")
	}
	if UserTenantID(user) != model.PlatformTenantID {
		return nil, NotFound("课程不存在")
	}
	if agency, err := s.isAgencyMember(user.ID); err != nil {
		return nil, err
	} else if agency {
		return nil, NotFound("公司账户没有课程")
	}
	owned := user.Role == model.UserRoleAdmin
	if !owned {
		var err error
		if owned, err = s.repo.UserOwnsCourse(user.ID); err != nil {
			return nil, err
		}
	}
	videos, _, err := s.courseVideos()
	if err != nil {
		return nil, err
	}
	view := &CourseView{Owned: owned, Lessons: make([]CourseLessonView, 0, courseLessonCount)}
	if intro := videos[courseIntroSlot]; intro != nil {
		if view.IntroURL, err = s.courseVideoURL(intro); err != nil {
			return nil, err
		}
	}
	for number := 1; number <= courseLessonCount; number++ {
		lesson := CourseLessonView{Number: number}
		if resource := videos[strconv.Itoa(number)]; owned && resource != nil {
			if lesson.URL, err = s.courseVideoURL(resource); err != nil {
				return nil, err
			}
			lesson.DurationMs = resource.DurationMs
		}
		view.Lessons = append(view.Lessons, lesson)
	}
	return view, nil
}

// AdminCourseVideos 列出介绍视频和 10 堂课的栏位，给后台「课程视频」页。
func (s *Service) AdminCourseVideos(actor *model.User) ([]CourseVideoSlot, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	videos, updated, err := s.courseVideos()
	if err != nil {
		return nil, err
	}
	slots := make([]CourseVideoSlot, 0, courseLessonCount+1)
	for _, slot := range courseVideoSlots() {
		item := CourseVideoSlot{Slot: slot}
		if resource := videos[slot]; resource != nil {
			at := updated[slot]
			item.ResourceID, item.Size, item.DurationMs, item.UpdatedAt = resource.ID, resource.Size, resource.DurationMs, &at
			if item.URL, err = s.courseVideoURL(resource); err != nil {
				return nil, err
			}
		}
		slots = append(slots, item)
	}
	return slots, nil
}

// SetCourseVideo 设置或清除（resourceID 为空）一个栏位的视频。只能用管理员自己上传的视频。
func (s *Service) SetCourseVideo(actor *model.User, slot, resourceID string) error {
	if err := s.RequireAdmin(actor); err != nil {
		return err
	}
	slot = strings.TrimSpace(slot)
	valid := false
	for _, known := range courseVideoSlots() {
		valid = valid || known == slot
	}
	if !valid {
		return BadAuthRequest("课程视频栏位无效")
	}
	toolID := courseVideoSlotPrefix + slot
	resourceID = strings.TrimSpace(resourceID)
	if resourceID == "" {
		return s.repo.DeleteStudioToolCover(toolID)
	}
	resource, err := s.repo.ResourceForUser(actor.ID, resourceID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return BadAuthRequest("视频不存在")
	}
	if err != nil {
		return err
	}
	if !isStudioCoverVideo(resource) {
		return BadAuthRequest("课程视频需要是 MP4 或 WebM 视频")
	}
	return s.repo.SaveStudioToolCover(model.StudioToolCover{ToolID: toolID, ResourceID: resourceID, UpdatedAt: time.Now().UTC()})
}

// resourceUploadLimitMB 返回这个账号单个上传文件的上限（MB）。平台管理员放宽，用来上传课程视频。
func (s *Service) resourceUploadLimitMB(userID string, policyMB int64) int64 {
	if policyMB >= adminResourceUploadMB {
		return policyMB
	}
	if user, err := s.repo.User(userID); err == nil && user.Role == model.UserRoleAdmin && UserTenantID(user) == model.PlatformTenantID {
		return adminResourceUploadMB
	}
	return policyMB
}
