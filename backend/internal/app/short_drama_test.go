package app

import (
	"encoding/json"
	"strings"
	"testing"

	"yingce/backend/internal/model"
)

func strPtr(value string) *string { return &value }

func TestShortDramaProjectLifecycle(t *testing.T) {
	svc, db := newStudioTestService(t)
	if _, err := svc.CreateShortDramaProject("user-a", ShortDramaProjectInput{ScriptText: strPtr("  ")}); err == nil {
		t.Fatal("empty script must be refused")
	}
	created, err := svc.CreateShortDramaProject("user-a", ShortDramaProjectInput{ScriptText: strPtr("INT. ROOM - NIGHT\r\nHello."), ScriptFileName: strPtr("your-jet_script.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if created.Title != "Your Jet Script" || created.AspectRatio != "9:16" || created.Style != "realism_cinematic" || created.Status != "draft" || created.ScriptText != "INT. ROOM - NIGHT\nHello." {
		t.Fatalf("unexpected project %+v", created)
	}
	if _, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{AspectRatio: strPtr("2:1")}); err == nil {
		t.Fatal("unknown ratio must be refused")
	}
	if _, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{Style: strPtr("watercolour")}); err == nil {
		t.Fatal("unknown style must be refused")
	}
	updated, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{AspectRatio: strPtr("16:9"), Style: strPtr("k_drama")})
	if err != nil || updated.AspectRatio != "16:9" || updated.Style != "k_drama" {
		t.Fatalf("update failed %+v %v", updated, err)
	}
	if _, err := svc.ShortDramaProject("user-b", created.ID); err == nil {
		t.Fatal("another user must not read the project")
	}
	list, err := svc.ShortDramaProjects("user-a")
	if err != nil || len(list) != 1 || list[0].ScriptText != "" {
		t.Fatalf("list should hold one project without the script %+v %v", list, err)
	}
	if err := db.Model(&updated.ShortDramaProject).Update("status", "analyzing").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{ScriptText: strPtr("new")}); err == nil {
		t.Fatal("script must be locked once analysis starts")
	}
	if renamed, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{Title: strPtr("Between Scrubs and Silk")}); err != nil || renamed.Title != "Between Scrubs and Silk" {
		t.Fatalf("rename must stay allowed %+v %v", renamed, err)
	}
	if err := svc.DeleteShortDramaProject("user-b", created.ID); err == nil {
		t.Fatal("another user must not delete the project")
	}
	if err := svc.DeleteShortDramaProject("user-a", created.ID); err != nil {
		t.Fatal(err)
	}
}

func TestShortDramaEpisodeViewKeepsEpisodesApart(t *testing.T) {
	full := ShortDramaState{
		Plan:    json.RawMessage(`{"title":"ep1"}`),
		Episode: &ShortDramaEpisode{Title: "one"},
		Cast:    &ShortDramaCast{Status: "ready"},
		More:    []*ShortDramaEpisodeSlot{{Number: 2, Plan: json.RawMessage(`{"title":"ep2"}`)}},
	}
	view := episodeView(full, 2)
	if string(view.Plan) != `{"title":"ep2"}` || view.Episode != nil || view.Cast == nil {
		t.Fatalf("view 2 = %+v", view)
	}
	view.Episode = &ShortDramaEpisode{Title: "two"}
	view.Edit = &ShortDramaEdit{Status: "running"}
	putEpisodeView(&full, 2, view)
	if full.Episode.Title != "one" || string(full.Plan) != `{"title":"ep1"}` {
		t.Fatalf("episode 1 changed: %+v", full)
	}
	slot := full.slot(2)
	if slot.Episode == nil || slot.Episode.Title != "two" || slot.Edit == nil || slot.Edit.Status != "running" {
		t.Fatalf("slot 2 = %+v", slot)
	}
	if got := shortDramaEpisodeNumbers(full); len(got) != 2 || got[1] != 2 {
		t.Fatalf("numbers = %v", got)
	}
	if ids := shortDramaPlanEntityIDs(json.RawMessage(`{"characters":[{"id":"mei"}],"props":[{"id":"bowl"}]}`)); !ids["character:mei"] || !ids["prop:bowl"] || ids["location:mei"] {
		t.Fatalf("ids = %v", ids)
	}
	merged := mergeShortDramaCast([]ShortDramaCastEntity{{ID: "mei", Kind: "character", Name: "Mei Ling"}}, []ShortDramaCastEntity{{ID: "mei_ling", Kind: "character", Name: "Mei Ling"}, {ID: "pilot", Kind: "character", Name: "Pilot"}})
	if len(merged) != 2 || merged[1].ID != "pilot" {
		t.Fatalf("merged = %+v", merged)
	}
}

func TestShortDramaShellPathExpandsHome(t *testing.T) {
	if got := shellPath("~/short-drama/web-a-ep2/script.user.txt"); got != `"$HOME/short-drama/web-a-ep2/script.user.txt"` {
		t.Fatalf("got %s", got)
	}
	if got := shellPath(`~/a"b$c`); got != `"$HOME/a\"b\$c"` {
		t.Fatalf("got %s", got)
	}
	if got := shellPath("/tmp/x y"); got != `'/tmp/x y'` {
		t.Fatalf("got %s", got)
	}
}

func TestMarkdownSection(t *testing.T) {
	doc := "# Top\n\n## Who can be in it\nages\n### detail\nmore\n## 1. The plan (stop 1)\nplan body\n**Price.** quote\nafter\n## 2. Pictures\npics"
	if got := markdownSection(doc, "## Who can be in it", ""); got != "## Who can be in it\nages\n### detail\nmore" {
		t.Fatalf("who = %q", got)
	}
	if got := markdownSection(doc, "## 1. The plan (stop 1)", "**Price.**"); got != "## 1. The plan (stop 1)\nplan body" {
		t.Fatalf("plan = %q", got)
	}
	if got := markdownSection(doc, "## Missing", ""); got != "" {
		t.Fatalf("missing = %q", got)
	}
}

func TestShortDramaAspect(t *testing.T) {
	if w, h, ok := shortDramaAspect("9:16"); !ok || w != 9 || h != 16 {
		t.Fatalf("9:16 = %v %v %v", w, h, ok)
	}
	if _, _, ok := shortDramaAspect("auto"); ok {
		t.Fatal("auto must not parse")
	}
}

func TestShortDramaScriptRemainder(t *testing.T) {
	source := "EP 1\nINT. ROOM - NIGHT\nMEI: “Hello.”\nShe leaves.\n\nEXT. STREET - DAY\nDARREN: Bye.\nHe waves."
	episode := "INT. ROOM - NIGHT\n\nMEI: \"Hello.\"\n\nShe  leaves."
	if got := shortDramaScriptRemainder(source, episode); got != "EXT. STREET - DAY\nDARREN: Bye.\nHe waves." {
		t.Fatalf("rest = %q", got)
	}
	if got := shortDramaScriptRemainder(source, "DARREN: Bye.\nHe waves."); got != "" {
		t.Fatalf("whole script used, rest = %q", got)
	}
	if got := shortDramaScriptRemainder(source, "not in it"); got != "" {
		t.Fatalf("unknown episode, rest = %q", got)
	}
}

func TestWithShortDramaVoices(t *testing.T) {
	plan := `{"characters":[{"id":"mei","voice":"a woman's voice of about 27, warm"},{"id":"dar","voice":"a man's voice of about 30, smooth"},{"id":"tan","voice":"a man's voice of about 55, gruff"}],
	"clips":[{"n":1,"audio":[{"who":"mei"},{"who":"dar"},{"who":"mei"},{"who":"tan"}]},{"n":2,"audio":[]}]}`
	state := ShortDramaState{Plan: json.RawMessage(plan), Cast: &ShortDramaCast{Entities: []ShortDramaCastEntity{
		{ID: "mei", Kind: "character", Voice: &ShortDramaVoice{Sample: "res-mei", SampleStatus: "ready", SampleSeconds: 7}},
		{ID: "dar", Kind: "character", Voice: &ShortDramaVoice{Sample: "res-dar", SampleStatus: "ready", SampleSeconds: 6.5}},
		{ID: "tan", Kind: "character", Voice: &ShortDramaVoice{Sample: "res-tan", SampleStatus: "ready", SampleSeconds: 5}},
	}}}
	prompt := "S1 (0.5-2.0s) Mei to Dar, a woman's voice of about 27, warm, calm: \"Hi.\"\nS2 (2.2-3.0s) Dar to Mei, a man's voice of about 30, smooth, cold: \"No.\"\nS3 (3.2-4.0s) Tan to Dar, a man's voice of about 55, gruff, angry: \"Go.\""
	params := map[string]any{"prompt": prompt, "medias": []any{map[string]any{"value": "img1", "role": "image_references"}}}
	out := withShortDramaVoices(params, state, 1)
	got := out["prompt"].(string)
	if !strings.Contains(got, "in the voice of audio 1, a woman's voice of about 27") || !strings.Contains(got, "in the voice of audio 2, a man's voice of about 30") {
		t.Fatalf("prompt = %s", got)
	}
	if strings.Contains(got, "audio 3") {
		t.Fatalf("tan is over the 15 s limit and must not be referenced: %s", got)
	}
	medias := out["medias"].([]any)
	if len(medias) != 3 || medias[1].(map[string]any)["value"] != "res-mei" || medias[2].(map[string]any)["value"] != "res-dar" {
		t.Fatalf("medias = %v", medias)
	}
	if params["prompt"] != prompt || len(params["medias"].([]any)) != 1 {
		t.Fatal("the stored params must not change")
	}
	if same := withShortDramaVoices(params, state, 2); same["prompt"] != prompt {
		t.Fatal("a clip with no speech keeps its prompt")
	}
}

func TestShortDramaChannelBeforePrefersRunningHub(t *testing.T) {
	rh := &model.ModelChannel{BaseURL: "https://llm.runninghub.ai/v1", SortOrder: 5}
	cw := &model.ModelChannel{BaseURL: "https://api.cloudwise.ai/api", SortOrder: 0}
	if !shortDramaChannelBefore(rh, cw) || shortDramaChannelBefore(cw, rh) {
		t.Fatal("RunningHub LLM must win over a lower sort order")
	}
	other := &model.ModelChannel{BaseURL: "https://x", SortOrder: 1}
	if !shortDramaChannelBefore(cw, other) {
		t.Fatal("otherwise the lower sort order wins")
	}
}

func TestShortDramaChangeStyleAfterAnalysis(t *testing.T) {
	svc, _ := newStudioTestService(t)
	created, err := svc.CreateShortDramaProject("user-a", ShortDramaProjectInput{ScriptText: strPtr("INT. ROOM - NIGHT\nHello.")})
	if err != nil {
		t.Fatal(err)
	}
	item, _ := svc.repo.ShortDramaProject("user-a", created.ID)
	item.Status, item.Phase = "analyzed", "cast"
	state := ShortDramaState{Plan: json.RawMessage(`{"style_id":"realism_cinematic","style":"live action"}`), Cast: &ShortDramaCast{Status: "ready", Entities: []ShortDramaCastEntity{{ID: "a", Kind: "character"}}}}
	if err := svc.saveShortDramaState(item, state); err != nil {
		t.Fatal(err)
	}
	style := "anime"
	if _, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{Style: &style}); err != nil {
		t.Fatalf("change before pictures: %v", err)
	}
	item, _ = svc.repo.ShortDramaProject("user-a", created.ID)
	after := readShortDramaState(item)
	if item.Style != "anime" || item.Phase != "script" || after.Cast != nil || !strings.Contains(string(after.Plan), `"style_id":"anime"`) {
		t.Fatalf("style=%s phase=%s cast=%v plan=%s", item.Style, item.Phase, after.Cast, after.Plan)
	}
	after.Cast = &ShortDramaCast{Status: "ready", Entities: []ShortDramaCastEntity{{ID: "a", Kind: "character", Face: &ShortDramaGen{Status: "succeeded"}}}}
	_ = svc.saveShortDramaState(item, after)
	back := "realism_cinematic"
	if _, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{Style: &back}); err == nil {
		t.Fatal("pictures exist: changing the style must be refused")
	}
}
