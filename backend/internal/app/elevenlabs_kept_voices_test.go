package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"yingce/backend/internal/model"
)

func TestKeepStudioVoiceOnElevenLabs(t *testing.T) {
	t.Setenv("CANVAS_PUBLIC_BASE_URL", "https://studio.example")
	svc, db := newStudioTestService(t)
	var mu sync.Mutex
	actions, fail, calls := []string{}, true, 0
	listing, removed, lastName := []map[string]any{}, []string{}, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		action := r.Header.Get("X-TC-Action")
		actions = append(actions, action)
		if action == "DescribeVoices" {
			_ = json.NewEncoder(w).Encode(map[string]any{"Response": map[string]any{"ErrorCode": 0, "Voices": listing}})
			return
		}
		if action == "DeleteVoice" {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			removed = append(removed, body["VoiceId"].(string))
		}
		if action != "CloneVoice" {
			_, _ = io.WriteString(w, `{"Response":{"ErrorCode":0}}`)
			return
		}
		calls++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		lastName, _ = body["VoiceProfile"].(map[string]any)["Name"].(string)
		if url, _ := body["AudioUrl"].(string); !strings.HasPrefix(url, "https://studio.example/") || body["ExtParam"] != `{"engine":"tts-l1"}` {
			t.Errorf("unexpected clone body %v", body)
		}
		if fail {
			_, _ = io.WriteString(w, `{"Response":{"ErrorCode":422,"Msg":"too noisy"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"Response":{"ErrorCode":0,"VoiceId":"cloned-1"}}`)
	}))
	defer server.Close()
	old := shortDramaMPSHost
	shortDramaMPSHost = server.URL
	defer func() { shortDramaMPSHost = old }()

	const price = 880_000_000
	for _, item := range []any{
		&model.Resource{ID: "rec", UserID: "user-a", Provider: "local", ObjectKey: "a/rec.mp3", Kind: "audio", Status: model.ResourceStatusReady, MimeType: "audio/mpeg", DurationMs: 8000},
		&model.Resource{ID: "short", UserID: "user-a", Provider: "local", ObjectKey: "a/short.mp3", Kind: "audio", Status: model.ResourceStatusReady, MimeType: "audio/mpeg", DurationMs: 3500},
		&model.ModelChannel{ID: "el", Scope: model.ChannelScopeSystem, Enabled: true, Name: "ElevenLabs", APIKey: "id", SecretKey: "key"},
		&model.ChannelModel{ID: "keys", ChannelID: "el", ModelKey: "music", Capability: "audio", Protocol: shortDramaVoiceProtocol, BillingMode: "fixed_request", Enabled: true},
		&model.CreditAccount{UserID: "user-a", AvailableMicrocredits: price},
	} {
		if err := db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	voice, err := svc.CreateStudioVoice("user-a", "旁白", "upload", "rec", "")
	if err != nil {
		t.Fatal(err)
	}
	short, err := svc.CreateStudioVoice("user-a", "短的", "upload", "short", "")
	if err != nil {
		t.Fatal(err)
	}
	balance := func() int64 {
		var account model.CreditAccount
		db.First(&account, "user_id = ?", "user-a")
		if account.ReservedMicrocredits != 0 {
			t.Fatalf("reserved credits left over: %d", account.ReservedMicrocredits)
		}
		return account.AvailableMicrocredits
	}
	ctx := context.Background()
	// Windows 上第一次建立签名密钥会因为不能 sync 目录而报错，文件其实已经写好。
	_, _ = svc.signPublicResource("warm-up", "1")

	// 没有配置价格：功能关闭，不调用上游。
	if _, enabled, err := svc.ElevenLabsKeepPrice("user-a"); err != nil || enabled {
		t.Fatalf("feature must be off without a price: %v %v", enabled, err)
	}
	if _, err := svc.KeepStudioVoiceOnElevenLabs(ctx, "user-a", voice.ID); err == nil || calls != 0 {
		t.Fatalf("expected closed feature, err=%v calls=%d", err, calls)
	}
	for _, item := range []any{
		&model.ChannelModel{ID: "keep", ChannelID: "el", ModelKey: elevenLabsKeepModelKey, Capability: "audio", Protocol: "tencent-mps-elevenlabs-voice", BillingMode: "fixed_request", UnitPriceMicrocredits: price, PriceConfigured: true, Enabled: true, RouteOnly: true},
		&model.ChannelModelPriceTier{ID: "keep-tier", ChannelModelID: "keep", SelectorKey: "{}", SelectorJSON: "{}", BillingMode: "fixed_request", UnitPriceMicrocredits: price, PriceConfigured: true, Enabled: true},
	} {
		if err := db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	if got, enabled, err := svc.ElevenLabsKeepPrice("user-a"); err != nil || !enabled || got != price {
		t.Fatalf("price = %d %v %v", got, enabled, err)
	}
	if _, err := svc.KeepStudioVoiceOnElevenLabs(ctx, "user-a", short.ID); err == nil || calls != 0 {
		t.Fatal("short samples must be rejected before charging")
	}
	if _, err := svc.KeepStudioVoiceOnElevenLabs(ctx, "user-b", voice.ID); err == nil || calls != 0 {
		t.Fatal("other users must not keep this voice")
	}

	// 上游拒绝：全额退回，可以重试。
	if _, err := svc.KeepStudioVoiceOnElevenLabs(ctx, "user-a", voice.ID); err == nil || calls != 1 {
		t.Fatalf("expected upstream failure, calls=%d", calls)
	}
	if got := balance(); got != price {
		t.Fatalf("failed clone must be refunded, balance=%d", got)
	}
	failedName := lastName
	fail = false
	kept, err := svc.KeepStudioVoiceOnElevenLabs(ctx, "user-a", voice.ID)
	if err != nil || !kept.ElevenLabs || calls != 2 || balance() != 0 {
		t.Fatalf("kept=%+v err=%v calls=%d", kept, err, calls)
	}
	// 重复点击不会再扣款。
	if _, err := svc.KeepStudioVoiceOnElevenLabs(ctx, "user-a", voice.ID); err != nil || calls != 2 {
		t.Fatalf("second keep must be a no-op, err=%v calls=%d", err, calls)
	}
	if ids, err := svc.repo.KeptElevenLabsVoiceIDs(); err != nil || len(ids) != 1 || ids[0] != "cloned-1" {
		t.Fatalf("kept ids = %v %v", ids, err)
	}

	resolve := func(user, value string) (string, error) {
		input := canvasGenerationInput{Mode: "audio"}
		input.Config.InterfaceType, input.Config.AudioVoice = elevenLabsTTSProtocol, value
		err := svc.resolveElevenLabsVoice(user, &input)
		return input.Config.AudioVoice, err
	}
	if got, err := resolve("user-a", elevenLabsMyVoicePrefix+voice.ID); err != nil || got != "cloned-1" {
		t.Fatalf("own voice = %q %v", got, err)
	}
	if got, err := resolve("user-a", elevenLabsVoices[0].ID); err != nil || got != elevenLabsVoices[0].ID {
		t.Fatalf("preset voice = %q %v", got, err)
	}
	for _, bad := range [][2]string{{"user-b", elevenLabsMyVoicePrefix + voice.ID}, {"user-b", "cloned-1"}, {"user-a", elevenLabsMyVoicePrefix + short.ID}} {
		if _, err := resolve(bad[0], bad[1]); err == nil {
			t.Fatalf("must reject %v", bad)
		}
	}

	// 定期清理：还在用的、别的环境的、刚建立的都不动；没保存成功的和用户已删除的才删。
	old5 := "2025-01-01T00:00:00Z"
	listing = []map[string]any{
		{"VoiceId": "cloned-1", "Category": "cloned", "Name": lastName, "CreatedAt": old5},
		{"VoiceId": "orphan", "Category": "cloned", "Name": failedName, "CreatedAt": old5},
		{"VoiceId": "fresh", "Category": "cloned", "Name": failedName, "CreatedAt": time.Now().UTC().Format(time.RFC3339)},
		{"VoiceId": "foreign", "Category": "cloned", "Name": "my-someone-else", "CreatedAt": old5},
		{"VoiceId": elevenLabsVoices[0].ID, "Category": "system", "Name": "Alice", "CreatedAt": old5},
	}
	svc.cleanupElevenLabsVoices(ctx)
	if strings.Join(removed, ",") != "orphan" {
		t.Fatalf("removed = %v", removed)
	}
	removed = nil
	if _, err := svc.repo.DeleteStudioVoice("user-a", voice.ID); err != nil {
		t.Fatal(err)
	}
	listing = []map[string]any{
		{"VoiceId": "cloned-1", "Category": "cloned", "CreatedAt": old5},
		{"VoiceId": "foreign", "Category": "cloned", "CreatedAt": old5},
	}
	svc.cleanupElevenLabsVoices(ctx)
	if strings.Join(removed, ",") != "cloned-1" {
		t.Fatalf("removed after delete = %v", removed)
	}
}

func TestKeepStudioVoiceClaimedOnce(t *testing.T) {
	svc, db := newStudioTestService(t)
	if err := db.Create(&model.StudioVoice{ID: "v", UserID: "u"}).Error; err != nil {
		t.Fatal(err)
	}
	now := model.StudioVoice{}.CreatedAt.AddDate(2025, 0, 0)
	first, err := svc.repo.ClaimStudioVoiceElevenLabs("u", "v", now, now.Add(-elevenLabsKeepClaimFor))
	if err != nil || !first {
		t.Fatalf("first claim %v %v", first, err)
	}
	if again, _ := svc.repo.ClaimStudioVoiceElevenLabs("u", "v", now, now.Add(-elevenLabsKeepClaimFor)); again {
		t.Fatal("a running keep must not be claimed twice")
	}
	later := now.Add(2 * elevenLabsKeepClaimFor)
	if stale, _ := svc.repo.ClaimStudioVoiceElevenLabs("u", "v", later, later.Add(-elevenLabsKeepClaimFor)); !stale {
		t.Fatal("an interrupted keep must be claimable later")
	}
}
