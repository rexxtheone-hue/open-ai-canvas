package protocol

import (
	"context"
	"encoding/json"
	"testing"
)

func TestTencentVODElevenLabsMusic(t *testing.T) {
	adapter := officialPackageAdapter(t, "tencent-vod-elevenlabs.yingce-plugin", "tencent-vod-elevenlabs")
	ctx := context.Background()

	create, err := adapter.BuildCreate(ctx, RequestContext{BaseURL: "https://vod.intl.tencentcloudapi.com", Request: GenerationRequest{Model: "compose_v2.5", Prompt: " tense night market strings ", Duration: 20}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Method != "POST" || create.Path != "/" || create.Headers["X-TC-Action"] != "CreateAigcAudioTask" || create.Headers["X-TC-Version"] != "2018-07-17" {
		t.Fatalf("create spec = %#v", create)
	}
	raw := specBody(create.Body)
	assertJSONEqual(t, raw, `{"ModelName":"EL","ModelVersion":"compose_v2.5","Prompt":"tense night market strings","OutputConfig":{"StorageMode":"Temporary"}}`)

	create, err = adapter.BuildCreate(ctx, RequestContext{Request: GenerationRequest{Model: "sound_t2s_v3", Prompt: "rain on a metal roof", Duration: 6, ProviderOptions: map[string]map[string]any{"tencent-vod-elevenlabs": {"subAppId": "123"}}}})
	if err != nil {
		t.Fatal(err)
	}
	raw = specBody(create.Body)
	assertJSONEqual(t, raw, `{"SubAppId":123,"ModelName":"EL","ModelVersion":"sound_t2s_v3","Prompt":"rain on a metal roof","OutputConfig":{"StorageMode":"Temporary","Duration":6}}`)

	created, err := adapter.ParseCreate(ctx, []byte(`{"Response":{"TaskId":"t-1","RequestId":"r"}}`))
	if err != nil || created.TaskID != "t-1" || created.Status == StatusSucceeded || created.Status == StatusFailed {
		t.Fatalf("created = %#v err = %v", created, err)
	}
	if bad, err := adapter.ParseCreate(ctx, []byte(`{"Response":{"Error":{"Code":"AuthFailure.SignatureFailure","Message":"bad sig"},"RequestId":"r"}}`)); err == nil && bad.Status != StatusFailed {
		t.Fatalf("error response must fail: %#v", bad)
	}

	poll, err := adapter.BuildPoll(ctx, PollContext{TaskID: "t-1"})
	if err != nil {
		t.Fatal(err)
	}
	raw = specBody(poll.Body)
	if poll.Method != "POST" || poll.Headers["X-TC-Action"] != "DescribeTaskDetail" {
		t.Fatalf("poll spec = %#v", poll)
	}
	assertJSONEqual(t, raw, `{"TaskId":"t-1"}`)

	running, err := adapter.ParsePoll(ctx, PollContext{TaskID: "t-1"}, []byte(`{"Response":{"TaskType":"AigcAudioTask","Status":"PROCESSING","AigcAudioTask":{"Status":"PROCESSING","ErrCode":0}}}`))
	if err != nil || running.Status == StatusSucceeded || running.Status == StatusFailed {
		t.Fatalf("running = %#v err = %v", running, err)
	}
	done, err := adapter.ParsePoll(ctx, PollContext{TaskID: "t-1"}, []byte(`{"Response":{"Status":"FINISH","AigcAudioTask":{"Status":"FINISH","ErrCode":0,"Output":{"AudioInfos":[{"FileUrl":"https://vod.example/aigcAudioGenFile.mp3"}]}}}}`))
	if err != nil || done.Status != StatusSucceeded || done.Result == nil || len(done.Result.Audios) != 1 || done.Result.Audios[0].URL != "https://vod.example/aigcAudioGenFile.mp3" {
		t.Fatalf("done = %#v err = %v", done, err)
	}
	failed, err := adapter.ParsePoll(ctx, PollContext{TaskID: "t-1"}, []byte(`{"Response":{"Status":"FINISH","AigcAudioTask":{"Status":"FINISH","ErrCode":70000,"Message":"prompt rejected"}}}`))
	if failed.Status != StatusFailed && err == nil {
		t.Fatalf("failed = %#v err = %v", failed, err)
	}
}

func specBody(body any) any {
	raw, ok := body.([]byte)
	if !ok {
		return body
	}
	var value any
	_ = json.Unmarshal(raw, &value)
	return value
}
