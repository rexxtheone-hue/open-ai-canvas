package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestShortDramaFaceWithAge(t *testing.T) {
	got := shortDramaFaceWithAge("front-view shot, face close up of a Chinese Malaysian boy, with natural facial features", "8-year-old")
	if got != "front-view shot, face close up of an 8-year-old Chinese Malaysian boy, with natural facial features" {
		t.Fatalf("got %q", got)
	}
	got = shortDramaFaceWithAge("front-view shot, face close up of an elderly Malay Malaysian man", "75-year-old")
	if got != "front-view shot, face close up of a 75-year-old elderly Malay Malaysian man" {
		t.Fatalf("got %q", got)
	}
	got = shortDramaFaceWithAge("face close up of a Malaysian Chinese person of unclear age, with model facial features", "15-year-old")
	if got != "face close up of a 15-year-old Malaysian Chinese person, with model facial features" {
		t.Fatalf("got %q", got)
	}
	if shortDramaFaceWithAge("face close up of a man", "") != "face close up of a man" {
		t.Fatal("no age must leave the prompt alone")
	}
}

func TestApplyShortDramaAgesChains(t *testing.T) {
	str := func(s string) *string { return &s }
	num := func(n float64) *float64 { return &n }
	entities := []ShortDramaCastEntity{
		{ID: "ahkiat", Kind: "character"}, {ID: "ahkiat_8", Kind: "character"}, {ID: "ahkiat_15", Kind: "character"},
		{ID: "ahkiat_18", Kind: "character"}, {ID: "hamid", Kind: "character"}, {ID: "hamid_old", Kind: "character"},
		{ID: "photo", Kind: "prop"},
	}
	people := []shortDramaPlanPerson{
		{ID: "ahkiat", IsPerson: true}, {ID: "ahkiat_8", SameAs: "ahkiat", IsPerson: true}, {ID: "ahkiat_15", IsPerson: true},
		{ID: "ahkiat_18", IsPerson: true}, {ID: "hamid", IsPerson: true}, {ID: "hamid_old", IsPerson: true},
	}
	var answer shortDramaAgesAnswer
	answer.SamePerson = map[string]string{"ahkiat_15": "ahkiat", "ahkiat_18": "ahkiat", "hamid_old": "hamid"}
	answer.Characters = map[string]struct {
		Age   *string  `json:"age"`
		Years *float64 `json:"years"`
	}{
		"ahkiat": {str("38-year-old"), num(38)}, "ahkiat_8": {str("8-year-old"), num(8)}, "ahkiat_15": {str("15-year-old"), num(15)},
		"ahkiat_18": {str("18-year-old"), num(18)}, "hamid": {str("sixty-something"), num(60)}, "hamid_old": {str("75-year-old"), num(75)},
	}
	answer.Depicts = map[string][]string{"photo": {"hamid", "ahkiat_8"}}
	applyShortDramaAges(entities, people, answer)
	want := map[string]string{"ahkiat": "", "ahkiat_18": "ahkiat", "ahkiat_15": "ahkiat_18", "ahkiat_8": "ahkiat_15", "hamid": "", "hamid_old": "hamid"}
	for _, e := range entities {
		if e.Kind == "character" && e.AgeOf != want[e.ID] {
			t.Fatalf("%s ageOf %q, want %q", e.ID, e.AgeOf, want[e.ID])
		}
	}
	if entities[1].Age != "8-year-old" || len(entities[6].Depicts) != 2 {
		t.Fatalf("ages or depicts not applied: %+v", entities)
	}
}

func TestShortDramaFaceRequestWaits(t *testing.T) {
	entities := []ShortDramaCastEntity{
		{ID: "hamid", Name: "Pak Hamid", Kind: "character", Face: &ShortDramaGen{Status: "succeeded"}},
		{ID: "hamid_old", Name: "Hamid Tua", Kind: "character", AgeOf: "hamid", Age: "75-year-old", Prompts: map[string]any{"face": "face close up of a Malay man"}},
	}
	params, _, waiting := shortDramaFaceRequest(entities, &entities[1])
	if params != nil || waiting != "Pak Hamid" {
		t.Fatalf("must wait for Pak Hamid's face, got %v %q", params, waiting)
	}
	entities[0].Face.Media = "res1"
	entities[0].Age = "sixty-something"
	params, grid, _ := shortDramaFaceRequest(entities, &entities[1])
	if params == nil || !grid || params["model"] != shortDramaAgeFaceModel {
		t.Fatalf("want a reference face request, got %v", params)
	}
	text, _ := params["prompt"].(string)
	for _, want := range []string{"as a sixty-something person", "as a 75-year-old, about 11 years older than in the reference", "much greyer or white", "must not look like a copy"} {
		if !strings.Contains(text, want) {
			t.Fatalf("prompt misses %q:\n%s", want, text)
		}
	}
	if got := shortDramaAgeNow("8-year-old", "15-year-old"); got != "as an 8-year-old, about 7 years younger than in the reference" {
		t.Fatalf("got %q", got)
	}
	if !strings.Contains(shortDramaAgeChanges("8-year-old", "15-year-old"), "real child") {
		t.Fatal("an 8-year-old must be told to look like a child")
	}
}

func TestCarryShortDramaCastKeepsPictures(t *testing.T) {
	old := []ShortDramaCastEntity{{ID: "hamid", Kind: "character", Face: &ShortDramaGen{Media: "res1"}, AgeOf: ""}, {ID: "kiat18", Kind: "character", Words: true}}
	fresh := []ShortDramaCastEntity{{ID: "hamid", Kind: "character"}, {ID: "kiat18", Kind: "character", Prompts: map[string]any{"face": "x"}}}
	out := carryShortDramaCast(old, fresh)
	if out[0].Face == nil || out[0].Face.Media != "res1" || out[1].Words || out[1].Prompts == nil {
		t.Fatalf("carry wrong: %+v", out)
	}
}

func TestChatCacheLastUserMessage(t *testing.T) {
	body := map[string]interface{}{"messages": []interface{}{
		map[string]interface{}{"role": "system", "content": "manual"},
		map[string]interface{}{"role": "user", "content": "Continue."},
	}}
	chatCacheLastUserMessage(body, "anthropic/claude-haiku-5.5")
	last := body["messages"].([]interface{})[1].(map[string]interface{})
	blocks, ok := last["content"].([]interface{})
	if !ok || blocks[0].(map[string]interface{})["cache_control"] == nil {
		t.Fatalf("want a cache marker on the last user message, got %#v", last["content"])
	}
	other := map[string]interface{}{"messages": []interface{}{map[string]interface{}{"role": "user", "content": "hi"}}}
	chatCacheLastUserMessage(other, "deepseek/deepseek-v4.1-flash")
	if _, ok := other["messages"].([]interface{})[0].(map[string]interface{})["content"].(string); !ok {
		t.Fatal("a non-Claude model must be left alone")
	}
}

func TestShortDramaVoiceOwnerSharesAdultVoice(t *testing.T) {
	entities := []ShortDramaCastEntity{
		{ID: "kiat", Kind: "character", Age: "38-year-old", Voice: &ShortDramaVoice{Sample: "s38", SampleStatus: "ready"}},
		{ID: "kiat_18", Kind: "character", Age: "18-year-old", AgeOf: "kiat"},
		{ID: "kiat_15", Kind: "character", Age: "15-year-old", AgeOf: "kiat_18"},
		{ID: "kiat_8", Kind: "character", Age: "8-year-old", AgeOf: "kiat_15"},
		{ID: "hamid", Kind: "character", Age: "sixty-something"},
		{ID: "hamid_old", Kind: "character", Age: "75-year-old", AgeOf: "hamid"},
	}
	want := map[string]string{"kiat": "kiat", "kiat_18": "kiat", "kiat_15": "kiat_15", "kiat_8": "kiat_8", "hamid": "hamid", "hamid_old": "hamid"}
	for i := range entities {
		if got := shortDramaVoiceOwner(entities, &entities[i]).ID; got != want[entities[i].ID] {
			t.Fatalf("%s voice from %s, want %s", entities[i].ID, got, want[entities[i].ID])
		}
	}
}

func TestShortDramaNeedsVoiceOnlyAcrossClips(t *testing.T) {
	plan := `{"scenes":[{"id":"s15","lines":[{"n":1,"who":"adam","kind":"dialogue"},{"n":2,"who":"kiat_15","kind":"dialogue"}]},{"id":"s16","lines":[{"n":1,"who":"adam","kind":"dialogue"},{"n":2,"who":"adam_dad","kind":"dialogue"},{"n":3,"who":"kiat","kind":"dialogue"}]},{"id":"s7","lines":[{"n":1,"who":"kiat_18","kind":"dialogue"}]}],
	"clips":[{"n":12,"covers":[{"scene":"s15","line":1},{"scene":"s15","line":2}]},{"n":13,"covers":[{"scene":"s16","line":1},{"scene":"s16","line":2},{"scene":"s16","line":3}]},{"n":6,"covers":[{"scene":"s7","line":1}]}]}`
	state := ShortDramaState{Plan: json.RawMessage(plan)}
	entities := []ShortDramaCastEntity{
		{ID: "adam", Kind: "character"}, {ID: "adam_dad", Kind: "character"},
		{ID: "kiat", Kind: "character", Age: "38-year-old"}, {ID: "kiat_18", Kind: "character", Age: "18-year-old", AgeOf: "kiat"},
		{ID: "kiat_15", Kind: "character", Age: "15-year-old", AgeOf: "kiat_18"},
	}
	clips := shortDramaSpeakingClips(state)
	want := map[string]bool{"adam": true, "adam_dad": false, "kiat": true, "kiat_18": true, "kiat_15": false}
	for i := range entities {
		if got := shortDramaNeedsVoice(entities, &entities[i], clips); got != want[entities[i].ID] {
			t.Fatalf("%s needs voice %v, want %v", entities[i].ID, got, want[entities[i].ID])
		}
	}
	if !shortDramaNeedsVoice(entities, &entities[1], nil) {
		t.Fatal("without a clip outline every speaking character keeps its voice")
	}
}

func TestShortDramaVoiceDesignDefaults(t *testing.T) {
	kiat := []string{"阿杰：（轻声）Pak Hamid……", "旁白：我家和他家，只隔一道围篱。", "阿杰：妈，今年真的很忙……明年吧。"}
	adam := []string{"Adam：Abang ni Ah Kiat, kan?", "Adam：Atuk selalu cakap… tin ni tak boleh balik kosong."}
	if got := shortDramaVoiceLanguage(kiat); got != "zh" {
		t.Fatalf("kiat language %s", got)
	}
	if got := shortDramaVoiceLanguage(adam); got != "ms" {
		t.Fatalf("adam language %s", got)
	}
	if got := shortDramaVoiceLanguage([]string{"Tom: I'll be home before dinner, I promise."}); got != "en" {
		t.Fatalf("english language %s", got)
	}
	for _, scripts := range shortDramaVoiceScripts {
		for _, text := range scripts {
			if len([]rune(text)) < 100 {
				t.Fatalf("default script under 100 characters: %s", text)
			}
		}
	}
	prompt, text := shortDramaVoiceDesign("10-year-old", "man", "a young voice, bright, clear", "ms", "a kampung in Malaysia")
	if !strings.Contains(prompt, "very high-pitched") || !strings.HasPrefix(text, "Hari ini lepas sekolah") {
		t.Fatalf("child voice design wrong:\n%s\n%s", prompt, text)
	}
	for _, age := range []string{"10-year-old", "15-year-old"} {
		minor, _ := shortDramaVoiceDesign(age, "man", "a young boy's voice, a 10-year-old child, bright, clear", "ms", "")
		lower := strings.ToLower(minor)
		for _, banned := range []string{"year-old", "child", "boy", "kid", "teen", "young"} {
			if strings.Contains(lower, banned) {
				t.Fatalf("minor voice prompt says %q, ElevenLabs blocks it:\n%s", banned, minor)
			}
		}
		t.Log(minor)
	}
	t.Log(prompt)
	prompt, text = shortDramaVoiceDesign("38-year-old", "man", "a man's voice, warm, low, a little hoarse, tender", "zh", "a kampung in Malaysia")
	if !strings.Contains(prompt, "a 38-year-old man") || !strings.HasPrefix(text, "今天早上") {
		t.Fatalf("adult voice design wrong:\n%s\n%s", prompt, text)
	}
	t.Log(prompt)
	prompt, _ = shortDramaVoiceDesign("sixty-something", "man", "a man's voice, gentle, slow", "ms", "")
	t.Log(prompt)
}

func TestShortDramaChildrenKeepNoVoice(t *testing.T) {
	entities := []ShortDramaCastEntity{{ID: "adam", Kind: "character", Age: "10-year-old"}, {ID: "kiat", Kind: "character", Age: "38-year-old"}}
	clips := map[string]map[string]bool{"adam": {"1.12": true, "1.13": true}, "kiat": {"1.1": true, "1.2": true}}
	if shortDramaNeedsVoice(entities, &entities[0], clips) || shortDramaNeedsVoice(entities, &entities[0], nil) {
		t.Fatal("a 10-year-old must not get a designed voice")
	}
	if !shortDramaNeedsVoice(entities, &entities[1], clips) {
		t.Fatal("an adult speaking in two clips needs a voice")
	}
}

func TestShortDramaNoLookTellIsSkipped(t *testing.T) {
	if !shortDramaNoLookTell.MatchString("I couldn't look at the clips with Adam and Ah Kiat at 8 myself (clip 1, 2, 11); please check them") {
		t.Fatal("the no-look reminder must be recognised so it is left out")
	}
	if shortDramaNoLookTell.MatchString("clip 3 was left out") {
		t.Fatal("other notes stay")
	}
}

func TestClaudeAgentEffort(t *testing.T) {
	source := &canonicalAgentRequest{Messages: []map[string]interface{}{{"role": "user", "content": "hi"}}, ToolChoice: "auto", SystemPrompt: "s", Effort: "low"}
	out, err := expandCanonicalAgentRequest(source, providerConfig{Model: "anthropic/claude-sonnet-5.5", InterfaceType: "claude-api"}, false)
	if err != nil {
		t.Fatal(err)
	}
	thinking, _ := out.Claude["thinking"].(map[string]interface{})
	config, _ := out.Claude["output_config"].(map[string]interface{})
	if thinking["type"] != "adaptive" || config["effort"] != "low" {
		t.Fatalf("effort not applied: %v", out.Claude)
	}
	source.Effort = ""
	out, _ = expandCanonicalAgentRequest(source, providerConfig{Model: "anthropic/claude-sonnet-5.5", InterfaceType: "claude-api"}, false)
	if _, ok := out.Claude["output_config"]; ok {
		t.Fatal("no effort means the model's default")
	}
}

func TestElevenLabsVoicesToDelete(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	voices := []any{
		map[string]any{"VoiceId": "old-design", "Category": "design", "CreatedAt": "2026-12-01T17:00:00.123+08:00"},
		map[string]any{"VoiceId": "new-design", "Category": "design", "CreatedAt": "2026-12-01T19:30:00+08:00"},
		map[string]any{"VoiceId": "system", "Category": "system", "CreatedAt": "2025-01-01T00:00:00Z"},
		map[string]any{"VoiceId": "bad-date", "Category": "design", "CreatedAt": "yesterday"},
	}
	got := elevenLabsVoicesToDelete(voices, now)
	if len(got) != 1 || got[0] != "old-design" {
		t.Fatalf("got %v", got)
	}
}
