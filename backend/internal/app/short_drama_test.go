package app

import (
	"encoding/json"
	"fmt"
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
	more := "## 6. Close\nintro\n\n**More episodes.** When the user picked several\nepisodes, the next one.\n\n## 7. Edit\nedit"
	if got := markdownSection(more, "**More episodes.**", "## "); got != "**More episodes.** When the user picked several\nepisodes, the next one.\n" {
		t.Fatalf("more = %q", got)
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

func TestShortDramaIntroducedCharacters(t *testing.T) {
	state := ShortDramaState{
		Plan: json.RawMessage(`{"characters":[{"id":"a","name":"Aisyah"},{"id":"w","name":"Wei Jie"}]}`),
		More: []*ShortDramaEpisodeSlot{
			{Number: 2, Plan: json.RawMessage(`{"characters":[{"id":"w","name":"Wei Jie"},{"id":"l","name":"Auntie Lim"}]}`)},
			{Number: 3, Plan: json.RawMessage(`{"characters":[{"id":"x","name":"Encik Tan"}]}`)},
		},
	}
	if got := shortDramaIntroducedCharacters(state, 1); len(got) != 0 {
		t.Fatalf("ep1 = %v", got)
	}
	if got := strings.Join(shortDramaIntroducedCharacters(state, 2), ","); got != "Aisyah,Wei Jie" {
		t.Fatalf("ep2 = %q", got)
	}
	if got := strings.Join(shortDramaIntroducedCharacters(state, 3), ","); got != "Aisyah,Wei Jie,Auntie Lim" {
		t.Fatalf("ep3 = %q", got)
	}
}

func TestShortDramaSubtitleLanguage(t *testing.T) {
	for _, c := range [][2]string{{"ms", "ms"}, {"zh", "zh"}, {"", "en"}, {"fr", "en"}} {
		if got := shortDramaSubtitleLanguage(c[0]); got != c[1] {
			t.Fatalf("%q = %q", c[0], got)
		}
	}
}

func TestWithShortDramaTailFrame(t *testing.T) {
	params := map[string]any{
		"prompt": "Look.\nImage reference 1 (location stall): the stall.\nImage reference 2 (character A): A.\nContinuity: clean.",
		"medias": []any{map[string]any{"value": "r1", "role": "image_references"}, map[string]any{"value": "r2", "role": "image_references"}},
	}
	out := withShortDramaTailFrame(params, "frame")
	lines := strings.Split(planString(out["prompt"]), "\n")
	if len(lines) != 5 || !strings.HasPrefix(lines[3], "Image reference 3 (the previous shot's last frame)") {
		t.Fatalf("prompt = %q", out["prompt"])
	}
	medias := out["medias"].([]any)
	if len(medias) != 3 || medias[2].(map[string]any)["value"] != "frame" {
		t.Fatalf("medias = %v", medias)
	}
	if len(params["medias"].([]any)) != 2 || strings.Contains(planString(params["prompt"]), "last frame") {
		t.Fatal("stored params changed")
	}
}

func TestShortDramaClipsAfter(t *testing.T) {
	raw := []byte(`{"clips":[{"n":1,"scene":"s1","seconds":10},{"n":2,"scene":"s1","seconds":10},{"n":3,"scene":"s2","seconds":10},{"n":4,"scene":"s2","seconds":10,"extends":3}]}`)
	clips, _, _ := shortDramaClipsFromPlan(raw, map[int]map[string]any{})
	got := []int{}
	for _, c := range clips {
		got = append(got, c.After)
	}
	if fmt.Sprint(got) != "[0 1 0 0]" {
		t.Fatalf("after = %v", got)
	}
}

func TestShortDramaSynopsis(t *testing.T) {
	if got := shortDramaSynopsis("Wei Jie talks to Mom.\n\nBoth checks now pass, I changed files."); got != "Wei Jie talks to Mom." {
		t.Fatalf("got %q", got)
	}
}

func TestShortDramaLocaleTexts(t *testing.T) {
	state := ShortDramaState{
		Analysis: &ShortDramaAnalysis{Overview: ShortDramaOverview{Teaser: "A stall owner refuses.", Genre: "家庭剧", Tropes: []string{"family legacy", "传承"}}},
		More:     []*ShortDramaEpisodeSlot{{Number: 2, Title: "外婆的味道", Synopsis: "Wei Jie 在厨房里对着没打开的文件。"}},
	}
	got := shortDramaLocaleTexts(state, "en")
	for _, key := range []string{"genre", "trope.1", "slot.2.title", "slot.2.synopsis"} {
		if got[key] == "" {
			t.Fatalf("missing %s in %v", key, got)
		}
	}
	if _, ok := got["teaser"]; ok {
		t.Fatal("english teaser must not be translated for an english viewer")
	}
	applyShortDramaLocale(&state, map[string]string{"genre": "Family drama", "slot.2.title": "Grandma's Taste"})
	if state.Analysis.Overview.Genre != "Family drama" || state.More[0].Title != "Grandma's Taste" || state.Analysis.Overview.Tropes[1] != "传承" {
		t.Fatalf("applied = %+v %+v", state.Analysis.Overview, state.More[0])
	}
	if zh := shortDramaLocaleTexts(state, "zh"); zh["teaser"] == "" || zh["slot.2.title"] == "" {
		t.Fatalf("zh = %v", zh)
	}
}
