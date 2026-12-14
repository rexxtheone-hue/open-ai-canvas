package app

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSeedAudioReferenceReady(t *testing.T) {
	for _, item := range []struct {
		format string
		ms     int64
		want   bool
	}{{"mp3", 9000, true}, {"wav", 30000, true}, {"mp3", 41000, false}, {"mov,mp4,m4a,3gp,3g2,mj2", 9000, false}, {"", 0, false}} {
		if got := seedAudioReferenceReady(item.format, item.ms); got != item.want {
			t.Errorf("%s %d = %v", item.format, item.ms, got)
		}
	}
}

func TestCutSeedAudioReference(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("没有 ffmpeg")
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out.mp3")
	if output, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=d=45", "-c:a", "aac", "-f", "ipod", in).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	if err := cutSeedAudioReference(context.Background(), in, out); err != nil {
		t.Fatal(err)
	}
	if format, ms := probeAudioFormat(context.Background(), out); !seedAudioReferenceReady(format, ms) || ms < 28000 {
		t.Fatalf("format = %s duration = %d", format, ms)
	}
}

func TestPrepareSeedAudioReferencesLeavesOthersAlone(t *testing.T) {
	reference := providerMedia{ID: "r", StorageKey: "resource:r"}
	for name, input := range map[string]canvasGenerationInput{
		"别的模型": {Mode: "audio", ReferenceAudios: []providerMedia{reference}},
		"人声分离": {Mode: "audio", ReferenceAudios: []providerMedia{reference}, Metadata: map[string]any{"specialtyOptions": map[string]any{"audioMode": "stem_separation"}}},
	} {
		if name == "人声分离" {
			input.Config.InterfaceType = tack2aiAudioProtocol
		}
		if err := (&Service{}).prepareSeedAudioReferences(context.Background(), "u", &input); err != nil || input.ReferenceAudios[0].StorageKey != "resource:r" {
			t.Fatalf("%s: %v %+v", name, err, input.ReferenceAudios)
		}
	}
}
