package protocol

import (
	"context"
	"fmt"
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
	if create.Method != "POST" || create.Path != "/v1/audio/tasks" || !create.OriginPath || create.Headers["X-TD-Contract"] != "td.audio.v1" || create.Headers["Idempotency-Key"] != "task-1" {
		t.Fatalf("create = %#v", create)
	}
	body := manifestTestBody(t, create)
	if body["model"] != "seed-audio-1.0 OR" || body["prompt"] != "温柔的女声：欢迎来到马六甲" || body["mode"] != "audio_generation" || body["format"] != "wav" {
		t.Fatalf("body = %#v", body)
	}
	for _, absent := range []string{"voice", "speed", "speech_rate", "input", "metadata", "response_format", "audios", "audio_labels", "images"} {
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
	if body["format"] != "mp3" || fmt.Sprint(body["speech_rate"]) != "25" {
		t.Fatalf("body = %#v", body)
	}
	assertTack2aiAudioList(t, body, "audios", "https://cdn.example/a.mp3", "https://cdn.example/b.mp3")
	assertTack2aiAudioList(t, body, "audio_labels", "Audio1", "Audio2")

	imageCreate, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityAudio, Model: "seed-audio-1.0 OR", Prompt: "你好",
		Images: []MediaReference{{URL: "https://cdn.example/face.png", Kind: "image"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	assertTack2aiAudioList(t, manifestTestBody(t, imageCreate), "images", "https://cdn.example/face.png")
}

func assertTack2aiAudioList(t *testing.T, body map[string]any, key string, want ...string) {
	t.Helper()
	if got := fmt.Sprint(body[key]); got != fmt.Sprint(want) {
		t.Fatalf("%s = %s, want %v", key, got, want)
	}
}

func TestTack2aiAudioAsyncTaskReadsArtifacts(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-audio")
	created, err := adapter.ParseCreate(context.Background(), []byte(`{"id":"task_a","object":"task","status":"queued"}`))
	if err != nil || created.TaskID != "task_a" || created.Status != StatusPending {
		t.Fatalf("created = %#v err = %v", created, err)
	}
	pollAdapter := adapter.(interface {
		ParsePoll(context.Context, PollContext, []byte) (PollResult, error)
		BuildResult(context.Context, PollContext) (RequestSpec, error)
	})
	pc := PollContext{TaskID: "task_a", Model: "seed-audio-1.0 OR"}
	result, err := pollAdapter.BuildResult(context.Background(), pc)
	if err != nil || result.Path != "/v1/tasks/task_a/artifacts" {
		t.Fatalf("result = %#v err = %v", result, err)
	}
	done, err := pollAdapter.ParsePoll(context.Background(), pc, []byte(`{"artifacts":[{"type":"audio","content_url":"https://ai.tack2ai.cn/v1/a/content"}]}`))
	if err != nil || done.Status != StatusSucceeded || done.Result == nil || len(done.Result.Audios) != 1 || done.Result.Audios[0].URL != "https://ai.tack2ai.cn/v1/a/content" {
		t.Fatalf("done = %#v err = %v", done, err)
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

func TestTack2aiSeedAudio15Modes(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-audio")
	build := func(request GenerationRequest) (RequestSpec, error) {
		request.Capability = CapabilityAudio
		return adapter.BuildCreate(context.Background(), RequestContext{Request: request})
	}
	options := func(values map[string]any) map[string]any {
		return map[string]any{"specialtyOptions": values, "audioFormat": "wav"}
	}
	video := []MediaReference{{URL: "https://cdn.example/v.mp4", Kind: "video"}}
	audio := []MediaReference{{URL: "https://cdn.example/a.mp3", Kind: "audio"}}

	create, err := build(GenerationRequest{Model: "seed-audio-1.5 OR", Videos: video, Extra: options(map[string]any{"audioMode": "video_translation_dubbing", "targetLanguage": "ms"})})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, create)
	if body["mode"] != "video_translation_dubbing" || body["format"] != "mp3" || fmt.Sprint(body["target_languages"]) != "[ms]" {
		t.Fatalf("body = %#v", body)
	}
	assertTack2aiAudioList(t, body, "videos", "https://cdn.example/v.mp4")
	for _, absent := range []string{"prompt", "audios", "audio_labels", "images"} {
		if _, ok := body[absent]; ok {
			t.Fatalf("body = %#v, 不应发送 %s", body, absent)
		}
	}

	create, err = build(GenerationRequest{Model: "seed-audio-1.5 OR", Prompt: "@Audio1 你好", Audios: audio})
	if err != nil {
		t.Fatal(err)
	}
	if prompt := fmt.Sprint(manifestTestBody(t, create)["prompt"]); !strings.HasPrefix(prompt, "只要干净的人声，不要背景音乐") || !strings.HasSuffix(prompt, "\n@Audio1 你好") {
		t.Fatalf("文字配音要自动加不要配乐：%q", prompt)
	}

	create, err = build(GenerationRequest{Model: "seed-audio-1.5 OR", Prompt: "拆成对白和音乐", Audios: audio, Extra: options(map[string]any{"audioMode": "audio_separation"})})
	if err != nil {
		t.Fatal(err)
	}
	body = manifestTestBody(t, create)
	if body["prompt"] != "拆成对白和音乐" || body["mode"] != "audio_separation" || body["audio_labels"] != nil || body["videos"] != nil || body["target_languages"] != nil {
		t.Fatalf("body = %#v", body)
	}
	assertTack2aiAudioList(t, body, "audios", "https://cdn.example/a.mp3")

	for name, request := range map[string]GenerationRequest{
		"1.0 不支持翻译": {Model: "seed-audio-1.0 OR", Videos: video, Extra: options(map[string]any{"audioMode": "video_translation_dubbing", "targetLanguage": "ms"})},
		"缺目标语言":     {Model: "seed-audio-1.5 OR", Videos: video, Extra: options(map[string]any{"audioMode": "video_translation_dubbing"})},
		"翻译缺视频":     {Model: "seed-audio-1.5 OR", Extra: options(map[string]any{"audioMode": "video_translation_dubbing", "targetLanguage": "ms"})},
		"分离缺音频":     {Model: "seed-audio-1.5 OR", Prompt: "拆", Extra: options(map[string]any{"audioMode": "audio_separation"})},
		"1.5 不收参考图": {Model: "seed-audio-1.5 OR", Prompt: "你好", Images: []MediaReference{{URL: "https://cdn.example/f.png", Kind: "image"}}},
		"文字配音不收视频":  {Model: "seed-audio-1.5 OR", Prompt: "你好", Videos: video},
		"视频配音必须有台词": {Model: "seed-audio-1.5 OR", Videos: video, Extra: options(map[string]any{"audioMode": "video_dubbing"})},
	} {
		if _, err := build(request); err == nil {
			t.Errorf("%s：应当拒绝", name)
		}
	}
}
