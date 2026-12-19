package protocol

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func loadTack2aiVideoAdapter(t *testing.T) Adapter {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "plugin-packages", "tack2ai-video.yingce-plugin"))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParsePluginPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(pkg.ManifestRaw, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, adapter := range adapters {
		if adapter.Metadata().ID == "tack2ai-video" {
			return adapter
		}
	}
	t.Fatal("tack2ai-video provider adapter not found")
	return nil
}

func TestTack2aiVideoTextToVideo(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	create, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: "https://ai.tack2ai.cn", Request: GenerationRequest{
		Model: "seedance-2.5 OR-s", Prompt: "a cat", Duration: 12, AspectRatio: "9:16", Resolution: "1080P",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Method != "POST" || create.Path != "/v1/videos" || create.Headers["X-TD-Contract"] != "td.video.v1" {
		t.Fatalf("create spec = %#v", create)
	}
	body := create.Body.(map[string]any)
	if body["model"] != "seedance-2.5 OR-s" || body["prompt"] != "a cat" || body["mode"] != "text_to_video" || body["duration"] != 12 || body["ratio"] != "9:16" || body["resolution"] != "1080p" {
		t.Fatalf("body = %#v", body)
	}
	if _, exists := body["input"]; exists {
		t.Fatalf("text-to-video must not send input: %#v", body)
	}
}

func TestTack2aiVideoModes(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "seedance-2.5 stable", Prompt: "p", Duration: 25, Resolution: "2160p",
		Images: []MediaReference{{URL: "https://cdn.example/start.jpg", Role: "first_frame"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body := create.Body.(map[string]any)
	media, _ := body["input"].(map[string]any)["media"].([]any)
	if body["mode"] != "image_to_video" || body["resolution"] != "4k" || len(media) != 1 || media[0].(map[string]any)["type"] != "reference_image" || media[0].(map[string]any)["url"] != "https://cdn.example/start.jpg" {
		t.Fatalf("image body = %#v", body)
	}

	create, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "seedance-2.5 OR-s", Prompt: "p", Duration: 8,
		Images: []MediaReference{{URL: "https://cdn.example/ref.jpg", Role: "reference_image"}},
		Videos: []MediaReference{{URL: "https://cdn.example/m.mp4"}},
		Audios: []MediaReference{{URL: "https://cdn.example/v.mp3"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body = create.Body.(map[string]any)
	media, _ = body["input"].(map[string]any)["media"].([]any)
	if body["mode"] != "multi_ref" || len(media) != 3 {
		t.Fatalf("multi_ref body = %#v", body)
	}
	want := []string{"reference_image", "reference_video", "reference_audio"}
	for index, kind := range want {
		if media[index].(map[string]any)["type"] != kind {
			t.Fatalf("media = %#v", media)
		}
	}

	create, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "seedance-2.5 OR-s", Prompt: "p", Duration: 8,
		Images: []MediaReference{{URL: "https://cdn.example/ref.jpg", Role: "reference_image"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Body.(map[string]any)["mode"] != "multi_ref" || create.Body.(map[string]any)["resolution"] != "720p" {
		t.Fatalf("single reference image must be multi_ref: %#v", create.Body)
	}

	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "seedance-2.5 OR-s", Prompt: "p",
		Images: []MediaReference{{URL: "https://cdn.example/a.jpg", Role: "first_frame"}, {URL: "https://cdn.example/b.jpg", Role: "last_frame"}},
	}}); err == nil {
		t.Fatal("last frame must be rejected")
	}
}

func TestTack2aiVideoPollAndResult(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	created, err := adapter.ParseCreate(context.Background(), []byte(`{"id":"task_abc","object":"video","status":"queued","progress":0}`))
	if err != nil || created.TaskID != "task_abc" || created.Status != StatusPending {
		t.Fatalf("create = %#v err=%v", created, err)
	}
	poll, err := adapter.BuildPoll(context.Background(), PollContext{TaskID: "task_abc"})
	if err != nil || poll.Path != "/v1/videos/task_abc" {
		t.Fatalf("poll = %#v err=%v", poll, err)
	}
	running, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "task_abc"}, []byte(`{"id":"task_abc","status":"in_progress","progress":40}`))
	if err != nil || running.Status != StatusProcessing {
		t.Fatalf("running = %#v err=%v", running, err)
	}
	done, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "task_abc"}, []byte(`{"id":"task_abc","status":"completed","progress":100}`))
	if err != nil || done.Status != StatusSucceeded {
		t.Fatalf("done = %#v err=%v", done, err)
	}
	result, err := adapter.(ResultAdapter).BuildResult(context.Background(), PollContext{TaskID: "task_abc"})
	if err != nil || result.Path != "/v1/videos/task_abc/content" {
		t.Fatalf("result = %#v err=%v", result, err)
	}
	failed, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "task_abc"}, []byte(`{"id":"task_abc","status":"failed","error":{"code":"content_policy","message":"blocked"}}`))
	if err == nil && failed.Status != StatusFailed {
		t.Fatalf("failed = %#v err=%v", failed, err)
	}
}

func TestTack2aiVideoKling(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	first := MediaReference{URL: "https://cdn.example/a.jpg", Role: "first_frame", Order: 1}
	last := MediaReference{URL: "https://cdn.example/b.jpg", Role: "last_frame", Order: 2}
	ref := MediaReference{URL: "https://cdn.example/r.jpg", Role: "reference_image"}
	clip := MediaReference{URL: "https://cdn.example/m.mp4"}
	for name, tc := range map[string]struct {
		request GenerationRequest
		mode    string
		types   []string
	}{
		"text":       {GenerationRequest{Model: "kling-4.0-flash", Prompt: "p", Duration: 3}, "text_to_video", nil},
		"first":      {GenerationRequest{Model: "kling-4.0", Prompt: "p", Duration: 5, Images: []MediaReference{first}}, "image_to_video", []string{"reference_image"}},
		"first+last": {GenerationRequest{Model: "kling-4.0", Prompt: "p", Duration: 30, Images: []MediaReference{first, last}}, "first_last_frame", []string{"first_frame", "last_frame"}},
		"refs":       {GenerationRequest{Model: "kling-4.0", Prompt: "p", Duration: 5, Images: []MediaReference{ref}, Videos: []MediaReference{clip, clip}}, "multi_ref", []string{"reference_image", "reference_video", "reference_video"}},
	} {
		create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.request})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		body := create.Body.(map[string]any)
		if body["mode"] != tc.mode {
			t.Fatalf("%s: mode = %v", name, body["mode"])
		}
		input, _ := body["input"].(map[string]any)
		media, _ := input["media"].([]any)
		if len(media) != len(tc.types) {
			t.Fatalf("%s: media = %#v", name, media)
		}
		for i, kind := range tc.types {
			if media[i].(map[string]any)["type"] != kind {
				t.Fatalf("%s: media = %#v", name, media)
			}
		}
	}
	for name, request := range map[string]GenerationRequest{
		"audio":          {Model: "kling-4.0", Prompt: "p", Duration: 5, Audios: []MediaReference{{URL: "https://cdn.example/v.mp3"}}},
		"last only":      {Model: "kling-4.0", Prompt: "p", Duration: 5, Images: []MediaReference{last}},
		"frames+video":   {Model: "kling-4.0", Prompt: "p", Duration: 5, Images: []MediaReference{first, last}, Videos: []MediaReference{clip}},
		"flash 2 videos": {Model: "kling-4.0-flash", Prompt: "p", Duration: 5, Videos: []MediaReference{clip, clip}},
		"flash 21s":      {Model: "kling-4.0-flash", Prompt: "p", Duration: 21},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request}); err == nil {
			t.Fatalf("应拒绝 %s", name)
		}
	}
}

func TestTack2aiVideoKling45(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	first := MediaReference{URL: "https://cdn.example/a.jpg", Role: "first_frame", Order: 1}
	last := MediaReference{URL: "https://cdn.example/b.jpg", Role: "last_frame", Order: 2}
	ref := MediaReference{URL: "https://cdn.example/r.jpg", Role: "reference_image"}
	clip := MediaReference{URL: "https://cdn.example/m.mp4"}
	for _, modelKey := range []string{"kling-4.5 OR", "kling-4.5"} {
		for name, tc := range map[string]struct {
			request GenerationRequest
			mode    string
			media   int
		}{
			"text":       {GenerationRequest{Model: modelKey, Prompt: "p", Duration: 45, Resolution: "1080p"}, "text_to_video", 0},
			"first":      {GenerationRequest{Model: modelKey, Prompt: "p", Duration: 4, Images: []MediaReference{first}}, "image_to_video", 1},
			"reference":  {GenerationRequest{Model: modelKey, Prompt: "p", Duration: 5, Images: []MediaReference{ref}}, "image_to_video", 1},
			"first+last": {GenerationRequest{Model: modelKey, Prompt: "p", Duration: 5, Images: []MediaReference{first, last}}, "first_last_frame", 2},
		} {
			create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.request})
			if err != nil {
				t.Fatalf("%s %s: %v", modelKey, name, err)
			}
			body := create.Body.(map[string]any)
			if body["model"] != modelKey || body["mode"] != tc.mode {
				t.Fatalf("%s %s: model = %v, mode = %v", modelKey, name, body["model"], body["mode"])
			}
			input, _ := body["input"].(map[string]any)
			if media, _ := input["media"].([]any); len(media) != tc.media {
				t.Fatalf("%s %s: media = %#v", modelKey, name, media)
			}
		}
		for name, request := range map[string]GenerationRequest{
			"video":      {Model: modelKey, Prompt: "p", Duration: 5, Videos: []MediaReference{clip}},
			"audio":      {Model: modelKey, Prompt: "p", Duration: 5, Audios: []MediaReference{{URL: "https://cdn.example/v.mp3"}}},
			"two refs":   {Model: modelKey, Prompt: "p", Duration: 5, Images: []MediaReference{ref, ref}},
			"three":      {Model: modelKey, Prompt: "p", Duration: 5, Images: []MediaReference{first, last, ref}},
			"3 seconds":  {Model: modelKey, Prompt: "p", Duration: 3},
			"46 seconds": {Model: modelKey, Prompt: "p", Duration: 46},
		} {
			if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request}); err == nil {
				t.Fatalf("应拒绝 %s %s", modelKey, name)
			}
		}
	}
}

func TestTack2aiVideoWan3(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	first := MediaReference{URL: "https://cdn.example/a.jpg", Role: "first_frame", Order: 1}
	last := MediaReference{URL: "https://cdn.example/b.jpg", Role: "last_frame", Order: 2}
	ref := MediaReference{URL: "https://cdn.example/r.jpg", Role: "reference_image"}
	clip := MediaReference{URL: "https://cdn.example/m.mp4"}
	voice := MediaReference{URL: "https://cdn.example/v.mp3"}
	for _, modelKey := range []string{"wan3.0-video", "wan3.0-video-prime"} {
		for name, tc := range map[string]struct {
			request GenerationRequest
			mode    string
			types   []string
		}{
			"text":       {GenerationRequest{Duration: 2}, "text_to_video", nil},
			"first":      {GenerationRequest{Duration: 30, Images: []MediaReference{first}}, "image_to_video", []string{"reference_image"}},
			"first+last": {GenerationRequest{Duration: 5, Images: []MediaReference{first, last}}, "first_last_frame", []string{"first_frame", "last_frame"}},
			"refs":       {GenerationRequest{Duration: 5, Images: []MediaReference{ref}, Videos: []MediaReference{clip}, Audios: []MediaReference{voice}}, "multi_ref", []string{"reference_image", "reference_video", "reference_audio"}},
		} {
			tc.request.Model, tc.request.Prompt, tc.request.Resolution, tc.request.GenerateAudio = modelKey, "p", "1080p", true
			create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.request})
			if err != nil {
				t.Fatalf("%s %s: %v", modelKey, name, err)
			}
			body := create.Body.(map[string]any)
			if body["mode"] != tc.mode || body["resolution"] != "1080P" || body["ratio"] != "adaptive" || body["duration"] != tc.request.Duration {
				t.Fatalf("%s %s: body = %#v", modelKey, name, body)
			}
			parameters, hasParameters := body["parameters"].(map[string]any)
			if modelKey == "wan3.0-video" && parameters["audio"] != true {
				t.Fatalf("%s: 应发送 audio：%#v", name, body)
			}
			if _, exists := body["parameters"]; modelKey == "wan3.0-video-prime" && (hasParameters || exists) {
				t.Fatalf("%s: Prime 不能带 parameters：%#v", name, body)
			}
			input, _ := body["input"].(map[string]any)
			media, _ := input["media"].([]any)
			if len(media) != len(tc.types) {
				t.Fatalf("%s: media = %#v", name, media)
			}
			for i, kind := range tc.types {
				if media[i].(map[string]any)["type"] != kind {
					t.Fatalf("%s: media = %#v", name, media)
				}
			}
		}
		for name, request := range map[string]GenerationRequest{
			"style transfer": {Operation: "style_transfer", Videos: []MediaReference{clip}},
			"last only":      {Images: []MediaReference{last}},
			"first+ref":      {Images: []MediaReference{first, ref}},
			"frames+video":   {Images: []MediaReference{first, last}, Videos: []MediaReference{clip}},
		} {
			request.Model, request.Prompt, request.Duration, request.GenerateAudio = modelKey, "p", 5, true
			if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request}); err == nil {
				t.Fatalf("%s 应拒绝 %s", modelKey, name)
			}
		}
	}
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "wan3.0-video", Prompt: "p", Duration: 5, AspectRatio: "9:16"}})
	if err != nil {
		t.Fatal(err)
	}
	body := create.Body.(map[string]any)
	if parameters, _ := body["parameters"].(map[string]any); parameters["audio"] != false || body["ratio"] != "9:16" {
		t.Fatalf("关闭声音时要发送 audio=false：%#v", body)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "wan3.0-video-prime", Prompt: "p", Duration: 5}}); err == nil {
		t.Fatal("Prime 关闭声音应拒绝")
	}
	create, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "seedance-2.5 OR-s", Prompt: "p", Duration: 5}})
	if err != nil {
		t.Fatal(err)
	}
	body = create.Body.(map[string]any)
	if _, exists := body["parameters"]; exists || body["ratio"] != "16:9" || body["resolution"] != "720p" {
		t.Fatalf("Seedance 请求不应改变：%#v", body)
	}
}

func TestTack2aiVideoH3AndSeedanceJM(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	first := MediaReference{URL: "https://cdn.example/a.jpg", Role: "first_frame", Order: 1}
	last := MediaReference{URL: "https://cdn.example/b.jpg", Role: "last_frame", Order: 2}
	ref := MediaReference{URL: "https://cdn.example/r.jpg", Role: "reference_image"}
	clip := MediaReference{URL: "https://cdn.example/m.mp4"}
	build := func(request GenerationRequest) (map[string]any, error) {
		request.Prompt, request.Duration = "p", 5
		create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
		if err != nil {
			return nil, err
		}
		return create.Body.(map[string]any), nil
	}
	jm := []string{"seedance-2.5 jm", "seedance-2.0 jm", "seedance-2.0-fast jm", "seedance-2.0-mini jm"}
	for _, modelKey := range append([]string{"minimax h3"}, jm...) {
		for name, tc := range map[string]struct {
			images []MediaReference
			videos []MediaReference
			mode   string
			ratio  string
		}{
			"text":       {nil, nil, "text_to_video", "9:16"},
			"first":      {[]MediaReference{first}, nil, "image_to_video", "adaptive"},
			"first+last": {[]MediaReference{first, last}, nil, "first_last_frame", "adaptive"},
			"refs":       {[]MediaReference{ref}, []MediaReference{clip}, "multi_ref", "9:16"},
		} {
			body, err := build(GenerationRequest{Model: modelKey, AspectRatio: "9:16", Resolution: "480p", GenerateAudio: true, Images: tc.images, Videos: tc.videos})
			if err != nil {
				t.Fatalf("%s %s: %v", modelKey, name, err)
			}
			if body["mode"] != tc.mode || body["ratio"] != tc.ratio {
				t.Fatalf("%s %s: body = %#v", modelKey, name, body)
			}
			parameters, exists := body["parameters"].(map[string]any)
			if modelKey == "minimax h3" {
				if exists || body["resolution"] != "480P" {
					t.Fatalf("%s %s: body = %#v", modelKey, name, body)
				}
			} else if parameters["generate_audio"] != true || body["resolution"] != "480p" {
				t.Fatalf("%s %s: body = %#v", modelKey, name, body)
			}
		}
		if _, err := build(GenerationRequest{Model: modelKey, GenerateAudio: true, Images: []MediaReference{last}}); err == nil {
			t.Fatalf("%s 应拒绝只有尾帧", modelKey)
		}
	}
	for input, want := range map[string]string{"768P": "768P", "768p": "768P", "1080p": "1080P", "1440p": "2K", "2K": "2K"} {
		body, err := build(GenerationRequest{Model: "minimax h3", Resolution: input})
		if err != nil || body["resolution"] != want {
			t.Fatalf("H3 %s: %#v %v", input, body, err)
		}
	}
	for _, modelKey := range jm {
		body, err := build(GenerationRequest{Model: modelKey, Resolution: "2160p"})
		if err != nil {
			t.Fatal(err)
		}
		if parameters, _ := body["parameters"].(map[string]any); parameters["generate_audio"] != false || body["resolution"] != "4k" {
			t.Fatalf("%s: body = %#v", modelKey, body)
		}
		if _, err := build(GenerationRequest{Model: modelKey, Operation: "inpaint", GenerateAudio: true, Videos: []MediaReference{clip}}); err == nil {
			t.Fatalf("%s 应拒绝视频编辑", modelKey)
		}
	}
	body, err := build(GenerationRequest{Model: "seedance-2.5-flash OR-s", AspectRatio: "9:16", Resolution: "720p", GenerateAudio: true, Images: []MediaReference{first}})
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := body["parameters"]; exists || body["mode"] != "image_to_video" || body["ratio"] != "9:16" {
		t.Fatalf("Flash body = %#v", body)
	}
	if _, err := build(GenerationRequest{Model: "seedance-2.5-flash OR-s"}); err == nil {
		t.Fatal("Flash 关闭声音应拒绝")
	}
}

func TestTack2aiVideoSeedance26JM(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	first := MediaReference{URL: "https://cdn.example/a.jpg", Role: "first_frame", Order: 1}
	last := MediaReference{URL: "https://cdn.example/b.jpg", Role: "last_frame", Order: 2}
	ref := MediaReference{URL: "https://cdn.example/r.jpg", Role: "reference_image"}
	clip := MediaReference{URL: "https://cdn.example/m.mp4"}
	for _, modelKey := range []string{"seedance-2.6 jm", "seedance-2.6-flash jm"} {
		testTack2aiSeedance26(t, adapter, modelKey, first, last, ref, clip)
	}
}

func testTack2aiSeedance26(t *testing.T, adapter Adapter, modelKey string, first, last, ref, clip MediaReference) {
	for name, tc := range map[string]struct {
		images []MediaReference
		videos []MediaReference
		mode   string
	}{
		"text":       {nil, nil, "text_to_video"},
		"first":      {[]MediaReference{first}, nil, "image_to_video"},
		"first+last": {[]MediaReference{first, last}, nil, "first_last_frame"},
		"refs":       {[]MediaReference{ref}, []MediaReference{clip}, "multi_ref"},
	} {
		create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: modelKey, Prompt: "p", Duration: 5, AspectRatio: "9:16", Resolution: "1080p", Images: tc.images, Videos: tc.videos}})
		if err != nil {
			t.Fatalf("%s %s: %v", modelKey, name, err)
		}
		body := create.Body.(map[string]any)
		// 这条线路没有 adaptive，也不接受任何 parameters。
		if _, exists := body["parameters"]; exists || body["mode"] != tc.mode || body["ratio"] != "9:16" || body["resolution"] != "1080p" {
			t.Fatalf("%s %s: body = %#v", modelKey, name, body)
		}
	}
	for name, request := range map[string]GenerationRequest{
		"last only": {Model: modelKey, Prompt: "p", Duration: 5, Images: []MediaReference{last}},
		"edit":      {Model: modelKey, Prompt: "p", Duration: 5, Operation: "inpaint", Videos: []MediaReference{clip}},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request}); err == nil {
			t.Fatalf("%s 应拒绝 %s", modelKey, name)
		}
	}
}

func TestTack2aiVideoPixVerseV7(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	ref := MediaReference{URL: "https://cdn.example/r.jpg", Role: "reference_image"}
	clip := MediaReference{URL: "https://cdn.example/m.mp4"}
	for _, modelKey := range []string{"PixVerse-V7 OR", "PixVerse-V7"} {
		for name, tc := range map[string]struct {
			request    GenerationRequest
			mode       string
			resolution string
		}{
			"text 2k":  {GenerationRequest{Model: modelKey, Prompt: "p", Duration: 60, Resolution: "1440p"}, "text_to_video", "2k"},
			"image":    {GenerationRequest{Model: modelKey, Prompt: "p", Duration: 4, Resolution: "480p", Images: []MediaReference{{URL: "https://cdn.example/a.jpg", Role: "first_frame"}}}, "image_to_video", "480p"},
			"refs":     {GenerationRequest{Model: modelKey, Prompt: "p", Duration: 5, Resolution: "1080p", Images: []MediaReference{ref}, Videos: []MediaReference{clip}}, "multi_ref", "1080p"},
			"two refs": {GenerationRequest{Model: modelKey, Prompt: "p", Duration: 5, Images: []MediaReference{ref, ref}}, "multi_ref", "720p"},
		} {
			create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.request})
			if err != nil {
				t.Fatalf("%s %s: %v", modelKey, name, err)
			}
			body := create.Body.(map[string]any)
			if _, exists := body["parameters"]; exists || body["model"] != modelKey || body["mode"] != tc.mode || body["resolution"] != tc.resolution {
				t.Fatalf("%s %s: body = %#v", modelKey, name, body)
			}
		}
	}
}

func TestTack2aiVideoPixVerseV7ORFields(t *testing.T) {
	adapter := loadTack2aiVideoAdapter(t)
	build := func(model string) map[string]any {
		create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
			Model: model, Prompt: "p", Duration: 4, Resolution: "480p", AspectRatio: "9:16",
			Images: []MediaReference{{URL: "https://cdn.example/a.jpg", Role: "reference_image"}},
			Videos: []MediaReference{{URL: "https://cdn.example/m.mp4"}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return create.Body.(map[string]any)
	}
	or := build("PixVerse-V7 OR")
	for _, key := range []string{"duration", "ratio", "input", "reference_audios", "parameters"} {
		if _, exists := or[key]; exists {
			t.Fatalf("OR body has %s: %#v", key, or)
		}
	}
	if fmt.Sprint(or["seconds"]) != "4" || or["aspect_ratio"] != "9:16" || fmt.Sprint(or["reference_images"]) != "[https://cdn.example/a.jpg]" || fmt.Sprint(or["reference_videos"]) != "[https://cdn.example/m.mp4]" {
		t.Fatalf("OR body = %#v", or)
	}
	backup := build("PixVerse-V7")
	for _, key := range []string{"seconds", "aspect_ratio", "reference_images", "reference_videos"} {
		if _, exists := backup[key]; exists {
			t.Fatalf("backup body has %s: %#v", key, backup)
		}
	}
	if fmt.Sprint(backup["duration"]) != "4" || backup["ratio"] != "9:16" || backup["input"] == nil {
		t.Fatalf("backup body = %#v", backup)
	}
}
