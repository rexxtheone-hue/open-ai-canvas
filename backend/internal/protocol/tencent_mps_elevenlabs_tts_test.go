package protocol

import (
	"context"
	"testing"
)

func TestTencentMPSElevenLabsTTS(t *testing.T) {
	adapter := officialPackageAdapter(t, "tencent-mps-elevenlabs-tts.yingce-plugin", "tencent-mps-elevenlabs-tts")
	ctx := context.Background()

	create, err := adapter.BuildCreate(ctx, RequestContext{BaseURL: "https://mps.intl.tencentcloudapi.com", Request: GenerationRequest{Model: "elevenlabs_tts", Prompt: " Selamat Hari Raya, Ah Kiat. ", Extra: map[string]any{"audioVoice": "EXAVITQu4vr4xnSDxMaL"}}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Headers["X-TC-Action"] != "TextToSpeechAsync" || create.Headers["X-TC-Version"] != "2019-06-12" || create.Headers["X-TC-Region"] != "ap-singapore" {
		t.Fatalf("create spec = %#v", create)
	}
	assertJSONEqual(t, specBody(create.Body), `{"Text":"Selamat Hari Raya, Ah Kiat.","VoiceId":"EXAVITQu4vr4xnSDxMaL","ExtParam":"{\"engine\":\"tts-l1\"}"}`)

	create, err = adapter.BuildCreate(ctx, RequestContext{Request: GenerationRequest{Model: "elevenlabs_tts", Prompt: "hello"}})
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, specBody(create.Body), `{"Text":"hello","VoiceId":"CwhRBWXzGAHq8TQ4Fs17","ExtParam":"{\"engine\":\"tts-l1\"}"}`)

	created, err := adapter.ParseCreate(ctx, []byte(`{"Response":{"TaskId":"s-1","ErrorCode":0,"Msg":"success"}}`))
	if err != nil || created.TaskID != "s-1" {
		t.Fatalf("created = %#v err = %v", created, err)
	}
	poll, err := adapter.BuildPoll(ctx, PollContext{TaskID: "s-1"})
	if err != nil || poll.Headers["X-TC-Action"] != "DescribeTextToSpeechAsyncTask" {
		t.Fatalf("poll = %#v err = %v", poll, err)
	}
	running, err := adapter.ParsePoll(ctx, PollContext{TaskID: "s-1"}, []byte(`{"Response":{"Status":"processing","ErrorCode":100}}`))
	if err != nil || running.Status == StatusSucceeded || running.Status == StatusFailed {
		t.Fatalf("running = %#v err = %v", running, err)
	}
	done, err := adapter.ParsePoll(ctx, PollContext{TaskID: "s-1"}, []byte(`{"Response":{"Status":"success","AudioUrl":"https://speech.example/s.mp3","ErrorCode":0}}`))
	if err != nil || done.Status != StatusSucceeded || done.Result == nil || len(done.Result.Audios) != 1 || done.Result.Audios[0].URL != "https://speech.example/s.mp3" {
		t.Fatalf("done = %#v err = %v", done, err)
	}
	failed, err := adapter.ParsePoll(ctx, PollContext{TaskID: "s-1"}, []byte(`{"Response":{"Status":"fail","ErrorCode":-1,"Msg":"voice not found"}}`))
	if failed.Status != StatusFailed && err == nil {
		t.Fatalf("failed = %#v err = %v", failed, err)
	}
}
