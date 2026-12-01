package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestTencentMPSElevenLabsVoiceDesign(t *testing.T) {
	adapter := officialPackageAdapter(t, "tencent-mps-elevenlabs-voice.yingce-plugin", "tencent-mps-elevenlabs-voice")
	ctx := context.Background()

	create, err := adapter.BuildCreate(ctx, RequestContext{BaseURL: "https://mps.intl.tencentcloudapi.com", Request: GenerationRequest{Model: "voice_design", Prompt: " a Malay man in his sixties, warm and low "}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Method != "POST" || create.Path != "/" || create.Headers["X-TC-Action"] != "DesignVoiceAsync" || create.Headers["X-TC-Version"] != "2019-06-12" || create.Headers["X-TC-Region"] != "ap-singapore" {
		t.Fatalf("create spec = %#v", create)
	}
	body, _ := specBody(create.Body).(map[string]any)
	if body["Prompt"] != "a Malay man in his sixties, warm and low" || body["ExtParam"] != `{"engine":"tts-l1"}` {
		t.Fatalf("create body = %#v", body)
	}
	if text, _ := body["Text"].(string); len([]rune(text)) < 100 || !strings.HasPrefix(text, "It rained") {
		t.Fatalf("default preview text = %q", text)
	}

	create, err = adapter.BuildCreate(ctx, RequestContext{Request: GenerationRequest{Model: "voice_design", Prompt: "a calm woman",
		ProviderOptions: map[string]map[string]any{"tencent-mps-elevenlabs-voice": {"text": "Pagi tadi hujan sedikit, jadi udara terasa sejuk dan segar. Saya singgah di kedai hujung jalan untuk beli sarapan."}}}})
	if err != nil {
		t.Fatal(err)
	}
	body, _ = specBody(create.Body).(map[string]any)
	if text, _ := body["Text"].(string); !strings.HasPrefix(text, "Pagi tadi") {
		t.Fatalf("given preview text not used: %q", text)
	}

	created, err := adapter.ParseCreate(ctx, []byte(`{"Response":{"TaskId":"d-1","ErrorCode":0,"Msg":"success","RequestId":"r"}}`))
	if err != nil || created.TaskID != "d-1" || created.Status == StatusSucceeded || created.Status == StatusFailed {
		t.Fatalf("created = %#v err = %v", created, err)
	}
	if bad, err := adapter.ParseCreate(ctx, []byte(`{"Response":{"Error":{"Code":"AuthFailure.SignatureFailure","Message":"bad sig"},"RequestId":"r"}}`)); err == nil && bad.Status != StatusFailed {
		t.Fatalf("error response must fail: %#v", bad)
	}

	poll, err := adapter.BuildPoll(ctx, PollContext{TaskID: "d-1"})
	if err != nil {
		t.Fatal(err)
	}
	if poll.Headers["X-TC-Action"] != "DescribeDesignTask" {
		t.Fatalf("poll spec = %#v", poll)
	}
	assertJSONEqual(t, specBody(poll.Body), `{"TaskId":"d-1"}`)

	running, err := adapter.ParsePoll(ctx, PollContext{TaskID: "d-1"}, []byte(`{"Response":{"Status":"processing","ErrorCode":100}}`))
	if err != nil || running.Status == StatusSucceeded || running.Status == StatusFailed {
		t.Fatalf("running = %#v err = %v", running, err)
	}
	done, err := adapter.ParsePoll(ctx, PollContext{TaskID: "d-1"}, []byte(`{"Response":{"Status":"success","VoiceId":"v-1","AudioUrl":"https://speech.example/preview.mp3","ErrorCode":0}}`))
	if err != nil || done.Status != StatusSucceeded || done.Result == nil || len(done.Result.Audios) != 1 || done.Result.Audios[0].URL != "https://speech.example/preview.mp3" {
		t.Fatalf("done = %#v err = %v", done, err)
	}
	failed, err := adapter.ParsePoll(ctx, PollContext{TaskID: "d-1"}, []byte(`{"Response":{"Status":"fail","ErrorCode":-414,"Msg":"design voice preview failed: api return status 403"}}`))
	if failed.Status != StatusFailed && err == nil {
		t.Fatalf("failed = %#v err = %v", failed, err)
	}
}
