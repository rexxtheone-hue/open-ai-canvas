package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestTack2aiAudioTextOnly(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-audio")
	if !adapter.Metadata().RequiresPublicMediaURLs {
		t.Fatal("tack2ai 语音参考素材只收公网网址")
	}
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityAudio, Model: "seed-audio-1.0 OR", Prompt: "温柔的女声：欢迎来到马六甲",
		Extra: map[string]any{"audioFormat": "wav", "audioSpeed": "1", "audioVoice": "zh_female_vv_uranus_bigtts", "idempotencyKey": "task-1"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Method != "POST" || create.Path != "/v1/audio/speech" || !create.OriginPath || create.Headers["X-TD-Contract"] != "td.audio.v1" || create.Headers["Idempotency-Key"] != "task-1" {
		t.Fatalf("create = %#v", create)
	}
	body := manifestTestBody(t, create)
	if body["model"] != "seed-audio-1.0 OR" || body["input"] != "温柔的女声：欢迎来到马六甲" || body["mode"] != "audio_generation" || body["response_format"] != "wav" {
		t.Fatalf("body = %#v", body)
	}
	for _, absent := range []string{"voice", "speed", "metadata", "prompt"} {
		if _, ok := body[absent]; ok {
			t.Fatalf("body = %#v, 不应发送 %s", body, absent)
		}
	}
}

func TestTack2aiAudioReferences(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-audio")
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityAudio, Model: "seed-audio-1.0 OR", Prompt: "@Audio1 你好",
		Audios: []MediaReference{{URL: "https://cdn.example/a.mp3", Kind: "audio"}, {URL: "https://cdn.example/b.mp3", Kind: "audio"}},
		Extra:  map[string]any{"audioSpeed": "1.25"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, create)
	if body["response_format"] != "mp3" || body["speed"] != 1.25 {
		t.Fatalf("body = %#v", body)
	}
	metadata, _ := body["metadata"].(map[string]any)
	references, _ := metadata["references"].([]any)
	if len(references) != 2 || references[0].(map[string]any)["audio_url"] != "https://cdn.example/a.mp3" || references[1].(map[string]any)["audio_url"] != "https://cdn.example/b.mp3" {
		t.Fatalf("references = %#v", metadata)
	}

	imageCreate, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityAudio, Model: "seed-audio-1.0 OR", Prompt: "你好",
		Images: []MediaReference{{URL: "https://cdn.example/face.png", Kind: "image"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	imageBody := manifestTestBody(t, imageCreate)
	imageReferences, _ := imageBody["metadata"].(map[string]any)["references"].([]any)
	if len(imageReferences) != 1 || imageReferences[0].(map[string]any)["image_url"] != "https://cdn.example/face.png" {
		t.Fatalf("image references = %#v", imageBody["metadata"])
	}
}

func TestTack2aiAudioRejectsMixedReferences(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-audio")
	_, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityAudio, Model: "seed-audio-1.0 OR", Prompt: "你好",
		Audios: []MediaReference{{URL: "https://cdn.example/a.mp3", Kind: "audio"}},
		Images: []MediaReference{{URL: "https://cdn.example/face.png", Kind: "image"}},
	}})
	if err == nil || !strings.Contains(err.Error(), "二选一") {
		t.Fatalf("err = %v", err)
	}
}
