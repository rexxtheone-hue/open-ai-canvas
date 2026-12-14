package app

import (
	"testing"
	"time"

	"yingce/backend/internal/model"
)

func TestPresenterSavedOnceIsReusable(t *testing.T) {
	svc, db := newStudioTestService(t)
	user, other := &model.User{ID: "user-a"}, &model.User{ID: "user-b"}
	for _, resource := range []model.Resource{
		{ID: "face-1", UserID: "user-a", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"},
		{ID: "face-2", UserID: "user-a", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"},
		{ID: "rec-1", UserID: "user-a", Kind: "audio", Status: model.ResourceStatusReady, MimeType: "audio/mpeg", DurationMs: 12000},
		{ID: "rec-2", UserID: "user-a", Kind: "audio", Status: model.ResourceStatusReady, MimeType: "audio/mpeg"},
	} {
		if err := db.Create(&resource).Error; err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	if err := db.Create(&model.MediaUpload{ID: "up-1", UserID: "user-a", FileName: "a.png", ContentType: "image/png", Kind: "image", ResourceID: "face-1", UploadedAt: &now, ExpiresAt: now.Add(-time.Hour), CreatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}

	saved, err := svc.SavePresenter(user, SavePresenterInput{Name: "Rexx", ImageMediaIDs: []string{"up-1"}, VoiceMediaID: "rec-1"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := svc.Presenters(user)
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v %v", list, err)
	}
	got := list[0]
	if got.Name != "Rexx" || len(got.Images) != 1 || got.Images[0].MediaID != "face-1" || got.Images[0].URL == "" || got.Voice == nil || got.Voice.SampleMediaID != "rec-1" || got.Voice.SampleSeconds != 12 {
		t.Fatalf("presenter %+v voice %+v", got, got.Voice)
	}
	if list, _ := svc.Presenters(other); len(list) != 0 {
		t.Fatal("presenters must stay private to their owner")
	}

	// 在 Studio 里改资料不能弄丢配好的声音。
	if _, err := svc.SaveStudioCharacter("user-a", saved.ID, StudioCharacterInput{Name: "Rexx Law", ImageResourceIDs: []string{"face-1"}}); err != nil {
		t.Fatal(err)
	}
	// 只换照片，声音保持原样。
	updated, err := svc.SavePresenter(user, SavePresenterInput{PresenterID: saved.ID, ImageMediaIDs: []string{"face-2"}})
	if err != nil || updated.Name != "Rexx Law" || updated.Images[0].MediaID != "face-2" || updated.Voice == nil || updated.Voice.SampleMediaID != "rec-1" {
		t.Fatalf("updated %+v %v", updated, err)
	}
	// 只换声音，照片保持原样。
	updated, err = svc.SavePresenter(user, SavePresenterInput{PresenterID: saved.ID, VoiceMediaID: "rec-2"})
	if err != nil || updated.Images[0].MediaID != "face-2" || updated.Voice.SampleMediaID != "rec-2" {
		t.Fatalf("updated %+v %v", updated, err)
	}
	// 声音在 Studio 删除后，人物还在，只是没有声音。
	if err := svc.DeleteStudioVoice("user-a", updated.Voice.VoiceID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.Presenters(user); len(list) != 1 || list[0].Voice != nil {
		t.Fatalf("list %+v", list)
	}
}

func TestSavePresenterRejectsBadInputWithoutLeftovers(t *testing.T) {
	svc, db := newStudioTestService(t)
	user := &model.User{ID: "user-a"}
	for _, resource := range []model.Resource{
		{ID: "face-1", UserID: "user-a", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"},
		{ID: "rec-1", UserID: "user-a", Kind: "audio", Status: model.ResourceStatusReady, MimeType: "audio/mpeg"},
		{ID: "face-b", UserID: "user-b", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"},
		{ID: "rec-b", UserID: "user-b", Kind: "audio", Status: model.ResourceStatusReady, MimeType: "audio/mpeg"},
	} {
		if err := db.Create(&resource).Error; err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.SavePresenter(user, SavePresenterInput{Name: "Rexx", ImageMediaIDs: []string{"face-1"}}); err != nil {
		t.Fatal(err)
	}
	for _, input := range []SavePresenterInput{
		{Name: "空的"},
		{Name: "", ImageMediaIDs: []string{"face-1"}},
		{Name: "rexx", ImageMediaIDs: []string{"face-1"}},
		{Name: "x", ImageMediaIDs: []string{"face-b"}, VoiceMediaID: "rec-1"},
		{Name: "x", ImageMediaIDs: []string{"face-1"}, VoiceMediaID: "rec-b"},
		{Name: "x", ImageMediaIDs: []string{"face-1"}, VoiceID: "missing"},
		{PresenterID: "missing", Name: "x"},
	} {
		if _, err := svc.SavePresenter(user, input); err == nil {
			t.Fatalf("expected an error for %+v", input)
		}
	}
	if list, _ := svc.Presenters(user); len(list) != 1 {
		t.Fatalf("list %+v", list)
	}
	if voices, _ := svc.StudioVoices("user-a"); len(voices) != 0 {
		t.Fatalf("leftover voices %+v", voices)
	}
}
