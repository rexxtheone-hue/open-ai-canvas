package protocol

import "testing"

func TestManifestArtifactNotReadyKeepsPolling(t *testing.T) {
	adapter := manifestAdapter{manifest: Manifest{Response: ManifestResponse{ErrorPaths: []string{"error.code"}, MessagePaths: []string{"error.message"}}}}
	notReady := map[string]any{"error": map[string]any{"code": "artifact_not_ready", "message": "Task artifacts are not ready"}}
	if got := adapter.parse(notReady, PollContext{TaskID: "task-1"}); got.Status != StatusPending {
		t.Fatalf("status=%q, want pending", got.Status)
	}
	failed := map[string]any{"error": map[string]any{"code": "invalid_request", "message": "bad"}}
	if got := adapter.parse(failed, PollContext{TaskID: "task-1"}); got.Status != StatusFailed {
		t.Fatalf("status=%q, want failed", got.Status)
	}
}
