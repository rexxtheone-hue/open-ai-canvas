package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// 多集：第 1 集沿用 state 最上层的 plan / episode / edit；第 2 集起每集一个 slot，
// 有自己的剧本、分析步骤、plan、片段和剪辑，沙盒文件夹 <slug>-epN。角色与场景整部剧共用。

type ShortDramaEpisodeSlot struct {
	Number   int    `json:"number"`
	Title    string `json:"title"`
	Synopsis string `json:"synopsis,omitempty"`
	Script   string `json:"script"`
	// Rest 表示 Script 是上传剧本剩下的部分（自动分集）：这一集只从开头切一集的长度。
	Rest      bool                `json:"rest,omitempty"`
	Analysis  *ShortDramaAnalysis `json:"analysis,omitempty"`
	Plan      json.RawMessage     `json:"plan,omitempty"`
	Episode   *ShortDramaEpisode  `json:"episode,omitempty"`
	Edit      *ShortDramaEdit     `json:"edit,omitempty"`
	CreatedAt time.Time           `json:"createdAt"`
}

var shortDramaEpisodeSteps = []ShortDramaStep{
	{Key: "scenes", Label: "找出每一场"},
	{Key: "staging", Label: "润色剧本"},
	{Key: "details", Label: "补上细节"},
	{Key: "catalog", Label: "找出角色和地点"},
	{Key: "cast", Label: "新角色和场景的画面描述"},
	{Key: "check", Label: "检查计划"},
}

func shortDramaEpisodeFolder(projectID string, n int) string {
	if n <= 1 {
		return shortDramaFolder(projectID)
	}
	return fmt.Sprintf("%s-ep%d", shortDramaFolder(projectID), n)
}

func shortDramaRunKey(projectID string, n int) string {
	if n <= 1 {
		return projectID
	}
	return fmt.Sprintf("%s:ep%d", projectID, n)
}

func (state *ShortDramaState) slot(n int) *ShortDramaEpisodeSlot {
	for _, slot := range state.More {
		if slot != nil && slot.Number == n {
			return slot
		}
	}
	return nil
}

// episodePlan 是第 n 集的 plan（第 1 集是最上层的）。
func (state *ShortDramaState) episodePlan(n int) json.RawMessage {
	if n <= 1 {
		return state.Plan
	}
	if slot := state.slot(n); slot != nil {
		return slot.Plan
	}
	return nil
}

func (s *Service) updateShortDramaSlot(projectID, userID string, n int, change func(*ShortDramaState, *ShortDramaEpisodeSlot, *model.ShortDramaProject)) {
	item, err := s.repo.ShortDramaProject(userID, projectID)
	if err != nil || item == nil {
		return
	}
	state := readShortDramaState(item)
	slot := state.slot(n)
	if slot == nil {
		return
	}
	change(&state, slot, item)
	if err := s.saveShortDramaState(item, state); err != nil {
		slog.Warn("short drama slot save failed", "project", projectID, "episode", n, "error", err)
	}
}

type ShortDramaAddEpisodeInput struct {
	Title  string `json:"title"`
	Script string `json:"script"`
	Retry  int    `json:"retry"`
	// Continue：接着上传的剧本做下一集（Higgs 的 continue），剧本是上一集之后剩下的部分。
	Continue bool `json:"continue"`
}

// AddShortDramaEpisode 加一集（Higgs 的「+ Add episode」）：用户给集名和这一集的剧本，用整部剧的角色和场景分析。
func (s *Service) AddShortDramaEpisode(user *model.User, id string, input ShortDramaAddEpisodeInput) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	if item.Status != "analyzed" {
		return ShortDramaProjectView{}, BadAuthRequest("第 1 集分析完才能加集")
	}
	if _, _, err := s.shortDramaAgentModel(); err != nil {
		return ShortDramaProjectView{}, err
	}
	state := readShortDramaState(item)
	for _, slot := range state.More {
		if slot.Analysis != nil && slot.Analysis.Status == "running" {
			return ShortDramaProjectView{}, BadAuthRequest(fmt.Sprintf("第 %d 集还在分析", slot.Number))
		}
	}
	steps := make([]ShortDramaStep, len(shortDramaEpisodeSteps))
	copy(steps, shortDramaEpisodeSteps)
	for i := range steps {
		steps[i].Status = "waiting"
	}
	steps[0].Status = "running"
	analysis := &ShortDramaAnalysis{Status: "running", Steps: steps, StartedAt: time.Now().UTC()}
	var slot *ShortDramaEpisodeSlot
	if input.Retry > 1 {
		slot = state.slot(input.Retry)
		if slot == nil {
			return ShortDramaProjectView{}, NotFound("没有这一集")
		}
		if slot.Analysis != nil && slot.Analysis.Status == "completed" {
			return ShortDramaProjectView{}, BadAuthRequest("这一集已经分析好了")
		}
	} else if input.Continue {
		n := 2 + len(state.More)
		rest, err := s.shortDramaRestOfScript(item, state, n-1)
		if err != nil {
			return ShortDramaProjectView{}, err
		}
		slot = &ShortDramaEpisodeSlot{Number: n, Title: fmt.Sprintf("第 %d 集", n), Script: rest, Rest: true, CreatedAt: time.Now().UTC()}
		state.More = append(state.More, slot)
		state.Notice = ""
	} else {
		script := strings.TrimSpace(input.Script)
		if script == "" {
			return ShortDramaProjectView{}, BadAuthRequest("请写这一集的剧本")
		}
		n := 2 + len(state.More)
		title := strings.TrimSpace(input.Title)
		if title == "" {
			title = fmt.Sprintf("第 %d 集", n)
		}
		slot = &ShortDramaEpisodeSlot{Number: n, Title: title, Script: script, CreatedAt: time.Now().UTC()}
		state.More = append(state.More, slot)
	}
	slot.Analysis = analysis
	slot.Plan = nil
	if err := s.saveShortDramaState(item, state); err != nil {
		return ShortDramaProjectView{}, err
	}
	s.startShortDramaEpisodeRun(user, item.ID, slot.Number)
	return shortDramaView(item), nil
}

func shortDramaEpisodeAnalysisPrompt(item *model.ShortDramaProject, folder string, n int, title string, rest bool) string {
	cut := ""
	if rest {
		cut = `
The user asked to continue with the next episode of their uploaded script: script.user.txt holds what follows the previous episode. Read it whole first, as script.md section 1 says: skip page headers and production notes; an end card ("— 完 —", "THE END"), a disclaimer, an appendix of notes, setups and payoffs, or a cast list is not story. When nothing of it is story to film, call finish at once with summary exactly NO_STORY and do nothing else. Otherwise cut THIS episode from its start by its screen-time count, as script.md section 2 says: script.txt is only that part, and episode_lines cover only it. Give the episode a short title as plan.json "episode_title": the script's own title for it word for word when it has one, otherwise a new one ` + shortDramaNoteLanguage(item) + `.
`
	}
	return cut + fmt.Sprintf(`You are running inside OmniMuse Short Drama Studio, a web app. There is no chat: nobody reads your text and nobody answers questions. Work only through the tools. This studio allows up to 10 character pictures in one episode, not 8: the manual's "at most 8 character pictures" reads as 10 here, and check.py keeps 10.

This is episode %[3]d of the series %[4]q (look: style_id %[5]q, style %[6]q, aspect ratio %[7]s; a series keeps them). The user added it on the web page with the title %[8]q and wrote its script.

Everything is already in the episode folder %[1]s:
- script.user.txt: this episode's script, word for word as the user wrote it;
- script.full.txt: the whole series' script so far, this episode last;
- previous.plan.json: the previous episode's checked plan, with its people, places and things and their picture prompts.

Your task is ONLY this episode's plan, as the manual's "More episodes" says, then the picture prompts for anyone or anything new:
1. Save script.txt from script.user.txt (its lines from 1). Write plan.json in %[1]s with "previous_plan": "previous.plan.json", the same style_id, style and aspect_ratio, quality "480p", edit kinds ["montage", "screen_text", "subtitles"].
2. Copy every returning character, location and prop entry from previous.plan.json word for word (id, prompts, wardrobe, profile, age, voice, looks, picture job ids) and their reviews[] entries. Keep each returning id exactly as it was. Add new entries only for people, places and things this episode introduces.
3. Find the scenes; polish (the doctor pass, script.md section 3, which the user asked for: only where the viewer is told of an event and never sees it, add the action that shows it, at most one a scene, inside the scene's staging, never in script.txt; dialogue, names, ages, facts and places never change); write the staging and details, the states, left_out, hook and the clips outline, as the manual parts below define. Everything you need is below: do not read other references. Save each stage as its own part with check.py plan-put.
4. For each NEW character, location and prop only: the cast read, role, profile, wardrobe and voice, and the picture prompts exactly as references/pictures.md says (characters[].prompts face, outfit, sheet; locations[].prompt; props[].prompt). Never change a returning entry's prompts.
5. Run: cd %[1]s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" plan plan.json --script script.txt, then check.py pictures plan.json. Fix every problem until both pass. When check.py stops only because the plan screen, the price or plan_shown is missing, that is expected: do not write prices or plan_shown.
6. Unclear ages stay null. Do not ask anything. Never send, price or generate a picture, clip or audio.

Report progress with report_progress as you go: "scenes" after the scenes are found, "staging" after the script is polished, "details" after the staging and details are written, "catalog" after the people, places and things are in plan.json, "cast" after the new picture prompts are saved, "check" when the checks pass. Then call finish with summary = this episode's synopsis: one or two sentences for a viewer, ` + shortDramaNoteLanguage(item) + `.`,
		folder, folder, n, item.Title, item.Style, shortDramaStyleKind(item.Style), item.AspectRatio, title)
}

func (s *Service) runShortDramaEpisodeAnalysis(ctx context.Context, user *model.User, projectID string, n int) {
	fail := func(message string) {
		s.updateShortDramaSlot(projectID, user.ID, n, func(_ *ShortDramaState, slot *ShortDramaEpisodeSlot, _ *model.ShortDramaProject) {
			if slot.Analysis == nil || slot.Analysis.Status != "running" {
				return
			}
			now := time.Now().UTC()
			slot.Analysis.Status, slot.Analysis.Error, slot.Analysis.FinishedAt = "failed", message, &now
		})
	}
	defer func() {
		if r := recover(); r != nil {
			slog.Error("short drama episode analysis panic", "project", projectID, "episode", n, "panic", r)
			fail("分析出错了，请重新分析")
		}
	}()
	item, err := s.repo.ShortDramaProject(user.ID, projectID)
	if err != nil || item == nil {
		return
	}
	state := readShortDramaState(item)
	slot := state.slot(n)
	previous := state.episodePlan(n - 1)
	if slot == nil || len(previous) == 0 {
		fail("上一集还没分析好")
		return
	}
	full := []string{item.ScriptText}
	for k := 2; k <= n; k++ {
		if other := state.slot(k); other != nil {
			full = append(full, other.Script)
		}
	}
	folder := shortDramaEpisodeFolder(projectID, n)
	files := map[string]string{"script.user.txt": slot.Script, "script.full.txt": strings.Join(full, "\n\n"), "previous.plan.json": string(previous)}
	if _, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: "mkdir -p " + folder, TimeoutSeconds: 30}); err != nil {
		fail("沙盒开不起来：" + err.Error())
		return
	}
	for name, content := range files {
		if err := s.writeSandboxText(ctx, user, folder+"/"+name, content); err != nil {
			fail("写不进沙盒：" + err.Error())
			return
		}
	}
	manual, err := s.shortDramaPlanManual(true)
	if err != nil {
		fail("读不到 short-drama 说明书：" + err.Error())
		return
	}
	modelKey := shortDramaLightModel
	s.updateShortDramaSlot(projectID, user.ID, n, func(_ *ShortDramaState, slot *ShortDramaEpisodeSlot, _ *model.ShortDramaProject) {
		slot.Analysis.Folder, slot.Analysis.Model = folder, modelKey
	})
	summary := ""
	finished, failMessage := s.shortDramaAgentLoop(ctx, user, projectID, shortDramaAgentRun{
		Operation:   "short_drama_analysis",
		Prefer:      shortDramaLightModel,
		StallRounds: 25,
		Episode:     n,
		System:      shortDramaEpisodeAnalysisPrompt(item, folder, n, slot.Title, slot.Rest) + manual,
		FinishCheck: s.shortDramaPlanFinishCheck(ctx, user, folder, true),
		AllowNoStory: slot.Rest,
		First:       "Start. The files are saved; make this episode's plan.",
		Nudge:       "Nobody reads text here. Continue with the tools, and call finish once the checks pass.",
		OnFinish:    func(text string) { summary = strings.TrimSpace(text) },
		OnRound: func(round int) {
			s.updateShortDramaSlot(projectID, user.ID, n, func(_ *ShortDramaState, slot *ShortDramaEpisodeSlot, _ *model.ShortDramaProject) {
				slot.Analysis.Rounds = round
			})
		},
	})
	if ctx.Err() != nil {
		return
	}
	if !finished {
		fail(firstNonEmptyString(failMessage, "分析没有在限定步数内完成，请重新分析"))
		return
	}
	if summary == "NO_STORY" {
		// 照手册：剧本剩下的只有制作说明、附录这类不是剧情的东西，就没有下一集。
		s.updateShortDramaSlot(projectID, user.ID, n, func(state *ShortDramaState, _ *ShortDramaEpisodeSlot, _ *model.ShortDramaProject) {
			kept := []*ShortDramaEpisodeSlot{}
			for _, other := range state.More {
				if other != nil && other.Number != n {
					kept = append(kept, other)
				}
			}
			state.More = kept
			state.Notice = "剧本已经做完了，后面没有可以拍的剧情。"
		})
		return
	}
	raw, err := s.ReadSandboxFile(ctx, user, folder+"/plan.json", 4<<20)
	if err != nil || !json.Valid(raw) {
		fail("读不到分析结果 plan.json")
		return
	}
	entities, _ := shortDramaCastFromPlan(raw, item.Style)
	var named struct {
		EpisodeTitle string `json:"episode_title"`
	}
	_ = json.Unmarshal(raw, &named)
	s.updateShortDramaSlot(projectID, user.ID, n, func(state *ShortDramaState, slot *ShortDramaEpisodeSlot, _ *model.ShortDramaProject) {
		now := time.Now().UTC()
		slot.Plan = json.RawMessage(raw)
		if slot.Rest && strings.TrimSpace(named.EpisodeTitle) != "" {
			slot.Title = strings.TrimSpace(named.EpisodeTitle)
		}
		slot.Synopsis = firstNonEmptyString(shortDramaSynopsis(summary), slot.Synopsis)
		slot.Analysis.Status, slot.Analysis.FinishedAt = "completed", &now
		for i := range slot.Analysis.Steps {
			slot.Analysis.Steps[i].Status = "done"
		}
		if state.Cast != nil {
			state.Cast.Entities = mergeShortDramaCast(state.Cast.Entities, entities)
		}
	})
}

// mergeShortDramaCast 把新一集的角色、场景、道具加进整部剧的名单：同 id（或同类同名）的是回来的，保留原来的图。
func mergeShortDramaCast(existing, incoming []ShortDramaCastEntity) []ShortDramaCastEntity {
	seen := map[string]bool{}
	for _, entity := range existing {
		seen["id:"+entity.ID] = true
		seen[entity.Kind+":"+strings.ToLower(strings.TrimSpace(entity.Name))] = true
	}
	for _, entity := range incoming {
		if entity.ID == "" || seen["id:"+entity.ID] || seen[entity.Kind+":"+strings.ToLower(strings.TrimSpace(entity.Name))] {
			continue
		}
		existing = append(existing, entity)
		seen["id:"+entity.ID] = true
	}
	return existing
}

// shellPath 给沙盒路径加引号，但让开头的 ~/ 照样展开成家目录（单引号里的 ~ 不会展开）。
func shellPath(path string) string {
	if strings.HasPrefix(path, "~/") {
		rest := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`").Replace(path[2:])
		return `"$HOME/` + rest + `"`
	}
	return shellQuote(path)
}

// writeSandboxText 把文字分段 base64 写进沙盒文件（大剧本也不会超过命令长度）；任何一步失败都回报错误。
func (s *Service) writeSandboxText(ctx context.Context, user *model.User, path, content string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	const chunk = 60000
	tmp := shellPath(path + ".b64")
	run := func(command string) error {
		res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: command, TimeoutSeconds: 30})
		if err != nil {
			return err
		}
		if res.ExitCode == nil || *res.ExitCode != 0 {
			return fmt.Errorf("写 %s 失败：%s", path, firstRunes(res.Stderr, 200))
		}
		return nil
	}
	if err := run(": > " + tmp); err != nil {
		return err
	}
	for i := 0; i < len(encoded); i += chunk {
		end := min(i+chunk, len(encoded))
		if err := run(fmt.Sprintf("printf %%s %s >> %s", shellQuote(encoded[i:end]), tmp)); err != nil {
			return err
		}
	}
	return run(fmt.Sprintf("base64 -d %s > %s && rm -f %s && test -e %s", tmp, shellPath(path), tmp, shellPath(path)))
}

// episodeView 是第 n 集看到的 state：plan / episode / edit 换成那一集的，角色、聊天和多集名单共用。
func episodeView(state ShortDramaState, n int) ShortDramaState {
	if n <= 1 {
		return state
	}
	view := state
	view.Plan, view.Episode, view.Edit = nil, nil, nil
	if slot := state.slot(n); slot != nil {
		view.Plan, view.Episode, view.Edit = slot.Plan, slot.Episode, slot.Edit
	}
	return view
}

// putEpisodeView 把改过的第 n 集写回完整的 state。
func putEpisodeView(state *ShortDramaState, n int, view ShortDramaState) {
	if n <= 1 {
		*state = view
		return
	}
	if slot := state.slot(n); slot != nil {
		slot.Plan, slot.Episode, slot.Edit = view.Plan, view.Episode, view.Edit
	}
	state.Cast, state.Chat, state.Analysis = view.Cast, view.Chat, view.Analysis
}

// shortDramaEpisodeNumbers 是有资料的集数：1 和每个 slot。
func shortDramaEpisodeNumbers(state ShortDramaState) []int {
	out := []int{1}
	for _, slot := range state.More {
		if slot != nil {
			out = append(out, slot.Number)
		}
	}
	return out
}

// shortDramaPlanEntityIDs 是一集 plan 里出现的角色、地点、道具（kind:id）。
func shortDramaPlanEntityIDs(raw json.RawMessage) map[string]bool {
	out := map[string]bool{}
	var plan struct {
		Characters []map[string]any `json:"characters"`
		Locations  []map[string]any `json:"locations"`
		Props      []map[string]any `json:"props"`
	}
	if json.Unmarshal(raw, &plan) != nil {
		return out
	}
	for kind, list := range map[string][]map[string]any{"character": plan.Characters, "location": plan.Locations, "prop": plan.Props} {
		for _, e := range list {
			out[kind+":"+planString(e["id"])] = true
		}
	}
	return out
}

// shortDramaProbeTake 是手册的免费文件检查（PROBE）：画面形状、长度、有没有声音。不对的片段合成时会被拿掉，
// 这里先标在片段上，让用户剪辑前就知道要重拍。回传空字串表示没问题。
func (s *Service) shortDramaProbeTake(ctx context.Context, userID, resourceID, aspect string, seconds float64) string {
	url := s.resourcePublicPath(userID, resourceID)
	if url == "" {
		return ""
	}
	probeCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	out, err := exec.CommandContext(probeCtx, "ffprobe", "-v", "error", "-show_entries", "stream=codec_type,width,height:format=duration", "-of", "json", url).Output()
	if err != nil {
		return ""
	}
	var probe struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if json.Unmarshal(out, &probe) != nil {
		return ""
	}
	problems := []string{}
	audio, width, height := false, 0, 0
	for _, stream := range probe.Streams {
		switch stream.CodecType {
		case "audio":
			audio = true
		case "video":
			width, height = stream.Width, stream.Height
		}
	}
	if w, h, ok := shortDramaAspect(aspect); ok && width > 0 && height > 0 {
		if diff := float64(width)/float64(height) - w/h; diff > 0.03 || diff < -0.03 {
			problems = append(problems, fmt.Sprintf("画面是 %dx%d，不是 %s", width, height, aspect))
		}
	}
	var duration float64
	fmt.Sscanf(probe.Format.Duration, "%f", &duration)
	if seconds > 0 && duration > 0 && (duration < seconds-0.5 || duration > seconds+0.5) {
		problems = append(problems, fmt.Sprintf("长度是 %.1f 秒，不是 %.0f 秒", duration, seconds))
	}
	if !audio {
		problems = append(problems, "没有声音")
	}
	return strings.Join(problems, "；")
}

func shortDramaAspect(aspect string) (float64, float64, bool) {
	var w, h float64
	if _, err := fmt.Sscanf(aspect, "%f:%f", &w, &h); err != nil || w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}
