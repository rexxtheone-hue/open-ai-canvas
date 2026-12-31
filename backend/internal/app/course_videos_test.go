package app

import (
	"strings"
	"testing"

	"yingce/backend/internal/model"
)

func TestCourseVideosByOwnership(t *testing.T) {
	svc, db := newStudioTestService(t)
	// 第一次签名会生成密钥文件；Windows 不能同步目录，这一步会报错但文件已写好，之后正常读取。
	_, _ = svc.signPublicResource("warmup", "1")
	admin := &model.User{ID: "admin", Role: model.UserRoleAdmin}
	buyer := &model.User{ID: "buyer"}
	visitor := &model.User{ID: "visitor"}
	pending := &model.User{ID: "pending"}
	agencyUser := &model.User{ID: "agency-user"}
	tenantUser := &model.User{ID: "tenant-user", TenantID: "tenant-b"}
	for _, user := range []*model.User{admin, buyer, visitor, pending, agencyUser, tenantUser} {
		user.Username = user.ID
		if err := db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"intro-video", "lesson-video", "other-video"} {
		owner := "admin"
		if id == "other-video" {
			owner = "visitor"
		}
		if err := db.Create(&model.Resource{ID: id, UserID: owner, Kind: "video", Status: model.ResourceStatusReady, MimeType: "video/mp4", DurationMs: 61000}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&model.Resource{ID: "picture", UserID: "admin", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"}).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&model.PaymentOrder{ID: "o1", UserID: "buyer", ProductID: "course-599", Status: model.PaymentOrderCredited, IdempotencyKey: "k1"})
	db.Create(&model.PaymentOrder{ID: "o2", UserID: "pending", ProductID: "course-599", Status: model.PaymentOrderPending, IdempotencyKey: "k2"})
	db.Create(&model.PaymentOrder{ID: "o3", UserID: "visitor", ProductID: "topup-100", Status: model.PaymentOrderCredited, IdempotencyKey: "k3"})
	db.Create(&model.AgencyClient{ID: "client", Name: "Client"})
	db.Create(&model.AgencyClientMember{UserID: "agency-user", ClientID: "client", Role: "owner"})

	if err := svc.SetCourseVideo(visitor, "intro", "other-video"); err == nil {
		t.Fatal("non-admin must not set course videos")
	}
	if err := svc.SetCourseVideo(admin, "11", "lesson-video"); err == nil {
		t.Fatal("unknown slot must be rejected")
	}
	if err := svc.SetCourseVideo(admin, "2", "other-video"); err == nil {
		t.Fatal("course video must be the admin's own upload")
	}
	if err := svc.SetCourseVideo(admin, "2", "picture"); err == nil {
		t.Fatal("course video must be a video")
	}
	if err := svc.SetCourseVideo(admin, "intro", "intro-video"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetCourseVideo(admin, "2", "lesson-video"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetStudioToolCover(admin, "course-video-3", "picture"); err == nil {
		t.Fatal("the cover endpoint must not write course video slots")
	}

	covers, err := svc.StudioToolCovers()
	if err != nil {
		t.Fatal(err)
	}
	if len(covers) != 0 {
		t.Fatalf("course videos must stay out of the public cover list: %+v", covers)
	}

	for _, user := range []*model.User{visitor, pending} {
		view, err := svc.Course(user)
		if err != nil {
			t.Fatal(err)
		}
		if view.Owned || view.IntroURL == "" || len(view.Lessons) != 10 {
			t.Fatalf("%s: non-buyer should get the intro only: %+v", user.ID, view)
		}
		for _, lesson := range view.Lessons {
			if lesson.URL != "" {
				t.Fatalf("%s: non-buyer got lesson %d", user.ID, lesson.Number)
			}
		}
	}
	for _, user := range []*model.User{buyer, admin} {
		view, err := svc.Course(user)
		if err != nil {
			t.Fatal(err)
		}
		if !view.Owned || view.IntroURL == "" || len(view.Lessons) != 10 {
			t.Fatalf("%s: owner view wrong: %+v", user.ID, view)
		}
		for _, lesson := range view.Lessons {
			if (lesson.Number == 2) != (lesson.URL != "") {
				t.Fatalf("%s: only lesson 2 has a video, lesson %d url %q", user.ID, lesson.Number, lesson.URL)
			}
		}
		if got := view.Lessons[1]; !strings.Contains(got.URL, "lesson-video") || got.DurationMs != 61000 {
			t.Fatalf("lesson 2 should play the uploaded video: %+v", got)
		}
	}
	if _, err := svc.Course(agencyUser); err == nil {
		t.Fatal("agency members have no course")
	}
	if _, err := svc.Course(tenantUser); err == nil {
		t.Fatal("other tenants have no course")
	}
	if _, err := svc.Course(nil); err == nil {
		t.Fatal("course needs a signed-in user")
	}

	if _, err := svc.AdminCourseVideos(buyer); err == nil {
		t.Fatal("only admins list course video slots")
	}
	slots, err := svc.AdminCourseVideos(admin)
	if err != nil || len(slots) != 11 || slots[0].Slot != "intro" || slots[0].ResourceID != "intro-video" || slots[2].ResourceID != "lesson-video" || slots[1].ResourceID != "" {
		t.Fatalf("unexpected slots %+v %v", slots, err)
	}
	if err := svc.SetCourseVideo(admin, "2", ""); err != nil {
		t.Fatal(err)
	}
	if view, _ := svc.Course(buyer); view == nil || view.Lessons[1].URL != "" {
		t.Fatal("clearing a slot removes the lesson video")
	}
}

func TestAdminUploadLimitIsWiderForCourseVideos(t *testing.T) {
	svc, db := newStudioTestService(t)
	db.Create(&model.User{ID: "admin", Username: "admin", Role: model.UserRoleAdmin})
	db.Create(&model.User{ID: "user", Username: "user"})
	db.Create(&model.User{ID: "tenant-admin", Username: "tenant-admin", Role: model.UserRoleAdmin, TenantID: "tenant-b"})
	if got := svc.resourceUploadLimitMB("admin", 200); got != adminResourceUploadMB {
		t.Fatalf("platform admin limit = %d", got)
	}
	if got := svc.resourceUploadLimitMB("user", 200); got != 200 {
		t.Fatalf("user limit = %d", got)
	}
	if got := svc.resourceUploadLimitMB("tenant-admin", 200); got != 200 {
		t.Fatalf("tenant admin limit = %d", got)
	}
	if got := svc.resourceUploadLimitMB("admin", 4096); got != 4096 {
		t.Fatalf("a higher policy wins: %d", got)
	}
	if got := svc.resourceUploadLimitMB("missing", 200); got != 200 {
		t.Fatalf("unknown user limit = %d", got)
	}
}
