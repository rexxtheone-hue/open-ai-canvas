package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestTack2aiImageTextToImage(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	if !adapter.Metadata().RequiresPublicMediaURLs {
		t.Fatal("tack2ai 图片参考图只收公网网址")
	}
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "seedream-5.5", Prompt: "a cat", AspectRatio: "9:16", Resolution: "2k",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Method != "POST" || create.Path != "/v1/images/generations" || !create.OriginPath || create.Headers["X-TD-Contract"] != "td.image.v1" {
		t.Fatalf("create = %#v", create)
	}
	body := manifestTestBody(t, create)
	if body["model"] != "seedream-5.5" || body["prompt"] != "a cat" || body["size"] != "2K" || body["aspect_ratio"] != "9:16" || body["response_format"] != "url" || body["n"] != float64(1) {
		t.Fatalf("body = %#v", body)
	}
	for _, absent := range []string{"image", "thinking_level"} {
		if _, ok := body[absent]; ok {
			t.Fatalf("body = %#v, 不应发送 %s", body, absent)
		}
	}
}

func TestTack2aiImageEditsWithReferences(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityImage, Model: "banana-2.1", Prompt: "p", AspectRatio: "4:5", Resolution: "4k",
		ImageParameters: map[string]any{"thinkingLevel": "high"},
		Images: []MediaReference{
			{URL: "https://cdn.example/b.png", Order: 2},
			{URL: "https://cdn.example/a.png", Order: 1},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Path != "/v1/images/edits" {
		t.Fatalf("path = %s", create.Path)
	}
	body := manifestTestBody(t, create)
	images, _ := body["image"].([]any)
	if len(images) != 2 || images[0] != "https://cdn.example/a.png" || images[1] != "https://cdn.example/b.png" {
		t.Fatalf("image = %#v", body["image"])
	}
	if body["size"] != "4K" || body["aspect_ratio"] != "4:5" || body["response_format"] != "b64_json" || body["thinking_level"] != "high" {
		t.Fatalf("body = %#v", body)
	}
}

func TestTack2aiImageDefaultsAndLimits(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "seedream-5-pro", Prompt: "p"}})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, create)
	if body["size"] != "1K" {
		t.Fatalf("size = %#v", body["size"])
	}
	if _, ok := body["aspect_ratio"]; ok {
		t.Fatalf("空比例不应发送 aspect_ratio: %#v", body)
	}

	rejects := []GenerationRequest{
		{Model: "seedream-5.5", Prompt: "p", Resolution: "4k"},
		{Model: "seedream-5-pro", Prompt: "p", AspectRatio: "4:5"},
		{Model: "seedream-5.5", Prompt: "p", Images: make([]MediaReference, 9)},
		{Model: "banana-2.1", Prompt: "p", Images: make([]MediaReference, 15)},
	}
	for i := range rejects[2].Images {
		rejects[2].Images[i] = MediaReference{URL: "https://cdn.example/x.png"}
	}
	for i := range rejects[3].Images {
		rejects[3].Images[i] = MediaReference{URL: "https://cdn.example/x.png"}
	}
	for _, request := range rejects {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request}); err == nil {
			t.Fatalf("应拒绝 %s res=%s ratio=%s images=%d", request.Model, request.Resolution, request.AspectRatio, len(request.Images))
		}
	}
}

func TestTack2aiImageParsesURLAndBase64(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	result, err := adapter.ParseCreate(context.Background(), []byte(`{"created":1,"data":[{"url":"https://img.example/x.png","revised_prompt":"r"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Result == nil || len(result.Result.Images) != 1 || result.Result.Images[0].URL != "https://img.example/x.png" {
		t.Fatalf("result = %#v", result.Result)
	}
	inline, err := adapter.ParseCreate(context.Background(), []byte(`{"created":1,"data":[{"b64_json":"aW1n"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if inline.Result == nil || len(inline.Result.Images) != 1 || inline.Result.Images[0].DataURL != "data:image/png;base64,aW1n" {
		t.Fatalf("inline = %#v", inline.Result)
	}
	if rejected, err := adapter.ParseCreate(context.Background(), []byte(`{"error":{"code":"model_not_found","message":"no"}}`)); err == nil && rejected.Status != StatusFailed {
		t.Fatal("错误响应必须失败")
	}
}

func TestTack2aiImageAsyncTaskPollsAndReadsArtifacts(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	created, err := adapter.ParseCreate(context.Background(), []byte(`{"id":"task_abc","object":"task","model":"seedream-5.5","status":"queued"}`))
	if err != nil {
		t.Fatal(err)
	}
	if created.TaskID != "task_abc" || created.Status != StatusPending || created.Result != nil {
		t.Fatalf("created = %#v", created)
	}
	pollAdapter := adapter.(interface {
		BuildPoll(context.Context, PollContext) (RequestSpec, error)
		ParsePoll(context.Context, PollContext, []byte) (PollResult, error)
		BuildResult(context.Context, PollContext) (RequestSpec, error)
	})
	pc := PollContext{TaskID: "task_abc", Model: "seedream-5.5"}
	poll, err := pollAdapter.BuildPoll(context.Background(), pc)
	if err != nil || poll.Method != "GET" || poll.Path != "/v1/tasks/task_abc" {
		t.Fatalf("poll = %#v err = %v", poll, err)
	}
	for raw, want := range map[string]Status{`{"id":"task_abc","status":"unknown"}`: StatusProcessing, `{"id":"task_abc","status":"processing"}`: StatusProcessing, `{"id":"task_abc","status":"succeeded"}`: StatusSucceeded, `{"id":"task_abc","status":"failed","fail_reason":"bad"}`: StatusFailed} {
		state, err := pollAdapter.ParsePoll(context.Background(), pc, []byte(raw))
		if err != nil || state.Status != want {
			t.Fatalf("%s => %#v err=%v", raw, state, err)
		}
	}
	result, err := pollAdapter.BuildResult(context.Background(), pc)
	if err != nil || result.Path != "/v1/tasks/task_abc/artifacts" {
		t.Fatalf("result = %#v err = %v", result, err)
	}
	artifacts, err := pollAdapter.ParsePoll(context.Background(), pc, []byte(`{"object":"list","artifacts":[{"id":"a1","type":"image","mime_type":"image/png","content_url":"https://ai.tack2ai.cn/v1/files/a1/content"}]}`))
	if err != nil || artifacts.Status != StatusSucceeded || artifacts.Result == nil || len(artifacts.Result.Images) != 1 || artifacts.Result.Images[0].URL != "https://ai.tack2ai.cn/v1/files/a1/content" {
		t.Fatalf("artifacts = %#v err = %v", artifacts, err)
	}
}

func TestTack2aiImageOfficialSeedreamAndNanoBanana3(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	build := func(model, ratio, resolution string, refs int) (map[string]any, error) {
		images := make([]MediaReference, refs)
		for i := range images {
			images[i] = MediaReference{URL: "https://cdn.example/r.png", Order: i + 1}
		}
		create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
			Capability: CapabilityImage, Model: model, Prompt: "p", AspectRatio: ratio, Resolution: resolution, Images: images,
		}})
		if err != nil {
			return nil, err
		}
		return manifestTestBody(t, create), nil
	}
	body, err := build("doubao-seedream-5-5", "2:1", "2k", 10)
	if err != nil || body["size"] != "2K" || body["response_format"] != "url" {
		t.Fatalf("doubao-seedream-5-5 body = %#v err = %v", body, err)
	}
	if _, err := build("doubao-seedream-5-5", "2:1", "2k", 11); err == nil {
		t.Fatal("doubao-seedream-5-5 参考图最多 10 张")
	}
	if _, err := build("doubao-seedream-5-0-pro", "2:1", "1k", 0); err == nil {
		t.Fatal("doubao-seedream-5-0-pro 不支持 2:1")
	}
	if _, err := build("doubao-seedream-5-0-pro", "9:16", "4k", 0); err == nil {
		t.Fatal("doubao-seedream-5-0-pro 不支持 4K")
	}
	body, err = build("nano-banana-3", "9:21", "8k", 14)
	if err != nil || body["size"] != "8k" || body["aspect_ratio"] != "9:21" {
		t.Fatalf("nano-banana-3 body = %#v err = %v", body, err)
	}
	if _, ok := body["response_format"]; ok {
		t.Fatalf("nano-banana-3 不发 response_format：%#v", body)
	}
	if _, err := build("nano-banana-3", "1:8", "1k", 0); err == nil {
		t.Fatal("nano-banana-3 不支持 1:8")
	}
	if _, err := build("banana-2.1", "4:5", "8k", 0); err == nil {
		t.Fatal("banana-2.1 不支持 8K")
	}
}

func TestTack2aiImageMidjourney(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	build := func(ratio string, refs int) (RequestSpec, error) {
		images := make([]MediaReference, refs)
		for i := range images {
			images[i] = MediaReference{URL: "https://cdn.example/r.png", Order: i + 1}
		}
		return adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
			Capability: CapabilityImage, Model: "midjourney-v9", Prompt: "p", AspectRatio: ratio, Images: images,
		}})
	}
	create, err := build("3:4", 0)
	if err != nil || create.Path != "/v1/images/generations" {
		t.Fatalf("create = %#v err = %v", create, err)
	}
	body := manifestTestBody(t, create)
	if body["model"] != "midjourney-v9" || body["aspect_ratio"] != "3:4" || body["n"] != float64(1) {
		t.Fatalf("body = %#v", body)
	}
	for _, absent := range []string{"size", "response_format", "thinking_level", "image"} {
		if _, ok := body[absent]; ok {
			t.Fatalf("不应发送 %s：%#v", absent, body)
		}
	}
	if create, err = build("16:9", 20); err != nil || create.Path != "/v1/images/edits" {
		t.Fatalf("edits = %#v err = %v", create, err)
	}
	if _, err := build("2:3", 0); err == nil {
		t.Fatal("midjourney-v9 不支持 2:3")
	}
	if _, err := build("1:1", 21); err == nil {
		t.Fatal("midjourney-v9 参考图最多 20 张")
	}
}

func TestTack2aiImageMidjourneyV82(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	build := func(ratio, prompt string, refs int) (RequestSpec, error) {
		images := make([]MediaReference, refs)
		for i := range images {
			images[i] = MediaReference{URL: "https://cdn.example/r.png", Order: i + 1}
		}
		return adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
			Capability: CapabilityImage, Model: "midjourney-v8.2", Prompt: prompt, AspectRatio: ratio, Images: images,
		}})
	}
	create, err := build("21:9", "p", 0)
	if err != nil || create.Path != "/v1/images/generations" {
		t.Fatalf("create = %#v err = %v", create, err)
	}
	body := manifestTestBody(t, create)
	if body["model"] != "midjourney-v8.2" || body["aspect_ratio"] != "21:9" || body["n"] != float64(1) {
		t.Fatalf("body = %#v", body)
	}
	for _, absent := range []string{"size", "response_format", "thinking_level", "image"} {
		if _, ok := body[absent]; ok {
			t.Fatalf("不应发送 %s：%#v", absent, body)
		}
	}
	if create, err = build("2:3", "p", 1); err != nil || create.Path != "/v1/images/edits" {
		t.Fatalf("edits = %#v err = %v", create, err)
	}
	if _, err := build("4:5", "p", 0); err == nil {
		t.Fatal("midjourney-v8.2 不支持 4:5")
	}
	if _, err := build("1:1", "p", 2); err == nil {
		t.Fatal("midjourney-v8.2 参考图最多 1 张")
	}
	if _, err := build("1:1", strings.Repeat("字", 1025), 0); err == nil {
		t.Fatal("midjourney-v8.2 提示词最多 1024 字")
	}
}

func TestTack2aiImageGPTImage26(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	for _, item := range []struct{ model, ratio, resolution, quality, size, wantQuality string }{
		{"gpt-image-2.6-sunburst", "16:9", "2k", "high", "2048x1152", "high"},
		{"gpt-image-2.6-flare", "9:16", "4k", "low", "2160x3840", "low"},
		{"gpt-image-2.6-sunburst", "21:9", "1k", "", "1568x672", "medium"},
		{"gpt-image-2.6-flare", "", "", "", "1024x1024", "medium"},
	} {
		create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
			Capability: CapabilityImage, Model: item.model, Prompt: "p", AspectRatio: item.ratio, Resolution: item.resolution, Quality: item.quality,
		}})
		if err != nil {
			t.Fatalf("%+v: %v", item, err)
		}
		body := manifestTestBody(t, create)
		if body["size"] != item.size || body["quality"] != item.wantQuality || body["output_format"] != "png" || body["n"] != float64(1) {
			t.Fatalf("%+v: body = %#v", item, body)
		}
		for _, absent := range []string{"aspect_ratio", "response_format", "thinking_level", "image"} {
			if _, ok := body[absent]; ok {
				t.Fatalf("body = %#v, 不应发送 %s", body, absent)
			}
		}
	}
	// 其他模型不受影响。
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Capability: CapabilityImage, Model: "nano-banana-3", Prompt: "p", AspectRatio: "16:9", Resolution: "2k"}})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, create)
	if body["size"] != "2k" || body["aspect_ratio"] != "16:9" || body["quality"] != nil || body["output_format"] != nil {
		t.Fatalf("body = %#v", body)
	}
	for _, request := range []GenerationRequest{
		{Capability: CapabilityImage, Model: "gpt-image-2.6-sunburst", Prompt: "p", Resolution: "8k"},
		{Capability: CapabilityImage, Model: "gpt-image-2.6-sunburst", Prompt: "p", AspectRatio: "1:8"},
		{Capability: CapabilityImage, Model: "gpt-image-2.6-sunburst", Prompt: "p", Quality: "ultra"},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request}); err == nil {
			t.Fatalf("应拒绝 %#v", request)
		}
	}
}

func TestTack2aiImageBanana21Async(t *testing.T) {
	adapter := officialPackageAdapter(t, "tack2ai-video.yingce-plugin", "tack2ai-image")
	build := func(ratio, resolution string, refs int) (RequestSpec, error) {
		images := make([]MediaReference, refs)
		for i := range images {
			images[i] = MediaReference{URL: "https://cdn.example/r.png", Order: i + 1}
		}
		return adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
			Capability: CapabilityImage, Model: "banana-2.1 async", Prompt: "p", AspectRatio: ratio, Resolution: resolution, Images: images,
		}})
	}
	create, err := build("4:5", "4k", 0)
	if err != nil || create.Path != "/v1/images/generations" {
		t.Fatalf("create = %#v err = %v", create, err)
	}
	body := manifestTestBody(t, create)
	if body["model"] != "banana-2.1 async" {
		t.Fatalf("body = %#v", body)
	}
	for _, absent := range []string{"response_format", "thinking_level"} {
		if _, ok := body[absent]; ok {
			t.Fatalf("异步型号不发 %s：%#v", absent, body)
		}
	}
	if create, err = build("1:1", "1k", 14); err != nil || create.Path != "/v1/images/edits" {
		t.Fatalf("edits = %#v err = %v", create, err)
	}
	if _, err := build("1:1", "8k", 0); err == nil {
		t.Fatal("banana-2.1 async 不支持 8K")
	}
	if _, err := build("1:1", "1k", 15); err == nil {
		t.Fatal("banana-2.1 async 参考图最多 14 张")
	}
}
