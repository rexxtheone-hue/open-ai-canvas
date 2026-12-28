package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunMediaDownloadRetriesArtifactNotReady(t *testing.T) {
	policy := videoPollPolicy{Sleep: func(context.Context, time.Duration) error { return nil }}
	notReady := providerHTTPError{StatusCode: 400, Body: `{"error":{"code":"artifact_not_ready"}}`}
	calls := 0
	data, mimeType, err := runMediaDownload(context.Background(), policy, func(context.Context) ([]byte, string, error) {
		calls++
		if calls < 3 {
			return nil, "", notReady
		}
		return []byte("ok"), "audio/mpeg", nil
	})
	if err != nil || string(data) != "ok" || mimeType != "audio/mpeg" || calls != 3 {
		t.Fatalf("data=%q mime=%q err=%v calls=%d", data, mimeType, err, calls)
	}

	calls = 0
	_, _, err = runMediaDownload(context.Background(), policy, func(context.Context) ([]byte, string, error) {
		calls++
		return nil, "", notReady
	})
	if err == nil || calls != mediaDownloadTries {
		t.Fatalf("err=%v calls=%d", err, calls)
	}

	calls = 0
	denied := providerHTTPError{StatusCode: 403, Body: `{"error":{"code":"forbidden"}}`}
	_, _, err = runMediaDownload(context.Background(), policy, func(context.Context) ([]byte, string, error) {
		calls++
		return nil, "", denied
	})
	if !errors.As(err, &providerHTTPError{}) || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}
