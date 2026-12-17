package app

import (
	"bytes"
	"errors"
	"testing"

	"yingce/backend/internal/model"
)

func TestMediaUploadInParts(t *testing.T) {
	s, _ := newMediaRecoveryTestService(t)
	user := &model.User{ID: "parts-user", Email: "parts@example.com"}
	ticket, err := s.CreateMediaUpload(user, "https://example.com", "clip.png", "image/png")
	if err != nil {
		t.Fatal(err)
	}
	picture := mediaTestPNG(t)
	total := int64(len(picture))
	send := func(from, to int64) (int64, error) {
		return s.ReceiveMediaUploadPart(ticket.MediaID, "image/png", from, total, bytes.NewReader(picture[from:to]))
	}
	if received, err := send(0, 20); err != nil || received != 20 {
		t.Fatalf("received=%d err=%v", received, err)
	}
	// 回应丢了重发同一段，不会重复写入。
	if received, err := send(0, 20); err != nil || received != 20 {
		t.Fatalf("received=%d err=%v", received, err)
	}
	var mismatch *MediaUploadOffsetError
	if _, err := send(30, 40); !errors.As(err, &mismatch) || mismatch.Received != 20 {
		t.Fatalf("err=%v", err)
	}
	if confirmed := s.ConfirmMediaUploads(user, []string{ticket.MediaID}); confirmed[0].Status == "confirmed" {
		t.Fatal("没传完不能确认")
	}
	for range 2 {
		if received, err := send(20, total); err != nil || received != total {
			t.Fatalf("received=%d err=%v", received, err)
		}
	}
	if confirmed := s.ConfirmMediaUploads(user, []string{ticket.MediaID}); confirmed[0].Status != "confirmed" {
		t.Fatalf("%+v", confirmed)
	}
	if _, err := s.ReceiveMediaUploadPart("missing", "image/png", 0, 10, bytes.NewReader(picture[:10])); err == nil {
		t.Fatal("不存在的上传单应拒绝")
	}
	other, _ := s.CreateMediaUpload(user, "https://example.com", "big.mp4", "video/mp4")
	if _, err := s.ReceiveMediaUploadPart(other.MediaID, "video/mp4", 0, 1<<50, bytes.NewReader([]byte("x"))); err == nil {
		t.Fatal("超过大小上限应拒绝")
	}
}
