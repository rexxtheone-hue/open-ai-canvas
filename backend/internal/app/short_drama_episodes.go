package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// Short Drama Studio 第 3 步「剧集」：agent 照说明书「3. Clips」写好每段的分镜和视频 prompt，
// check.py clips 写出请求文件；网页上按生成后由后端送 Seedance。

type ShortDramaClip struct {
	N       int              `json:"n"`
	Scene   string           `json:"scene,omitempty"`
	Title   string           `json:"title,omitempty"`
	Seconds float64          `json:"seconds"`
	Prompt  string           `json:"prompt,omitempty"`
	Cast    []string         `json:"cast,omitempty"`
	Params  map[string]any   `json:"params,omitempty"`
	Take    *ShortDramaGen   `json:"take,omitempty"`
	Extra   []*ShortDramaGen `json:"extra,omitempty"`   // 一次生成多个版本时，其余的版本
	Cost    float64          `json:"cost,omitempty"`    // 用目前的模型和画质，生成一次的积分
	Extends int              `json:"extends,omitempty"` // 延续的上一段编号（手册 clips.md 第 8 节）
	// After 是同一场、紧接着的上一段编号：等它生成好，截它最后一格当这一段的参考图。
	After int    `json:"after,omitempty"`
	Takes   []string         `json:"takes,omitempty"`   // 显示用，读项目时重新签名
	// 旧版本的素材 ID（永久）。
	TakeResources []string `json:"takeResources,omitempty"`
}

// ShortDramaEpisodeSettings 是剧集页上方和每段控制列的选项：模型、画质、一次生成几个版本。
type ShortDramaEpisodeSettings struct {
	Model   string `json:"model"`
	Quality string `json:"quality"`
	Count   int    `json:"count"`
}

// shortDramaVideoModels 是 admin 在网页上可选的片段模型（一般用户固定 Seedance 2.5）：都读得懂 Seedance 写法的参考图和参考音频。
var shortDramaVideoModels = map[string]string{
	"seedance_2_5": "Seedance 2.5", "seedance_2_5_flash": "Seedance 2.5 Flash",
	"MODEL_000064": "Seedance 2.0", "MODEL_000065": "Seedance 2.0 Fast", "MODEL_000066": "Seedance 2.0 Mini",
	"wan_3_0": "Wan 3.0", "wan3_0_prime": "Wan 3.0 Prime",
}

var shortDramaQualities = map[string]bool{"480p": true, "720p": true}

func (settings ShortDramaEpisodeSettings) normalized() ShortDramaEpisodeSettings {
	// 一般用户不能选模型，一律 Seedance 2.5；admin 选的要在清单里。
	if _, ok := shortDramaVideoModels[settings.Model]; !ok {
		settings.Model = "seedance_2_5"
	}
	if !shortDramaQualities[settings.Quality] {
		settings.Quality = "480p"
	}
	if settings.Count < 1 {
		settings.Count = 1
	}
	if settings.Count > 4 {
		settings.Count = 4
	}
	return settings
}

// shortDramaClipParams 把 check.py 写好的请求换成网页上选的模型和画质。
func shortDramaClipParams(params map[string]any, settings ShortDramaEpisodeSettings) map[string]any {
	out := map[string]any{}
	for key, value := range params {
		out[key] = value
	}
	settings = settings.normalized()
	out["model"] = settings.Model
	out["resolution"] = settings.Quality
	delete(out, "draft")
	delete(out, "get_cost")
	return out
}

func (s *Service) priceShortDramaClips(ctx context.Context, user *model.User, episode *ShortDramaEpisode) {
	for i := range episode.Clips {
		clip := &episode.Clips[i]
		params := clip.Params
		if params == nil && clip.Extends > 0 {
			// 延续的那段还没写出请求：用上一段的请求、换成这段的秒数来估价。
			if parent := shortDramaClipByN(episode.Clips, clip.Extends); parent != nil && parent.Params != nil {
				params = map[string]any{}
				for key, value := range parent.Params {
					params[key] = value
				}
				params["duration"] = clip.Seconds
			}
		}
		if params == nil {
			continue
		}
		res, err := s.EstimateWorkflowCost(ctx, user, "video", shortDramaClipParams(params, episode.Settings))
		if err != nil {
			continue
		}
		if credits, ok := res["credits"].(float64); ok {
			clip.Cost = credits
		}
	}
	seconds := 0.0
	for _, clip := range episode.Clips {
		seconds += clip.Seconds
	}
	if seconds > 0 {
		duration := int(seconds + 0.999)
		if duration > 300 {
			duration = 300
		}
		// 报不出价时记成 -1（页面显示「价格待定」），免得每次轮询都重报。
		episode.MusicQuote = -1
		if res, err := s.EstimateWorkflowCost(ctx, user, "audio", map[string]any{"model": shortDramaMusicModel, "prompt": "Instrumental film score cue, no lyrics.", "duration": duration}); err == nil {
			if credits, ok := res["credits"].(float64); ok && credits > 0 {
				episode.MusicQuote = credits
			}
		}
	}
}

type ShortDramaEpisode struct {
	Settings  ShortDramaEpisodeSettings `json:"settings"`
	Status    string                    `json:"status"` // planning / planned / failed
	Error     string                    `json:"error,omitempty"`
	StartedAt time.Time                 `json:"startedAt"`
	Rounds    int                       `json:"rounds"`
	Title     string                    `json:"title,omitempty"`
	Synopsis  string                    `json:"synopsis,omitempty"`
	Clips     []ShortDramaClip          `json:"clips"`
	// MusicQuote 是这一集配乐的报价（ElevenLabs Music，按整集秒数），手册「The score's price」。
	MusicQuote float64 `json:"musicQuote,omitempty"`
}

func shortDramaClipsPrompt(item *model.ShortDramaProject, folder string) string {
	return fmt.Sprintf(`You are running inside OmniMuse Short Drama Studio, a web app. There is no chat: nobody reads your text and nobody answers questions. Work only through the tools.

The plan (%s/plan.json) is checked and every picture is made: each character's sheet job id, each location's and prop's job id are saved in plan.json. Quality is 480p drafts, aspect ratio %s.

Your task now is ONLY step "3. Clips" up to the request files, following the clips reference (read references/clips.md first):
1. Group the scenes into clips, design the shots, time the speech and write each clip's prompt in its fixed order; paste what check.py lines plan.json <n> prints into each prompt word for word. Save the full clips list in plan.json.
2. Forward extensions are off in this studio (the user turned them off: a reference video costs too much). Every clip is made on its own: "extends" is null on every clip, and every clip after the first of its scene carries "standalone": "forward extensions are off in this studio". Keep the same scene's clips continuous through their opening lines, references and staging instead. Write batch files for every clip.
3. Dialogue that is not English: right after the Audio part's language line, add one pronunciation line only for the few non-English words in this clip's quoted lines that a video model is likely to say wrong: words spelled like English words but said differently, glottal-stop endings, loanwords. Choose them on purpose, never all the words and never at random; usually one to four. Never respell an English word. Respell a name only when it is spoken inside a quoted line, never a name that is only in the directions. Common words a model already says right (for Malay: saya, makan, dulu, tak ada) need nothing. When no word is risky, leave the line out. Example for Malay: Pronunciation: native Malaysian Malay, never English pronunciation. "Chik" sounds like "cheek" but short, with a clipped glottal stop at the end. "Sambal" is "SAHM-bahl", both a's as in "father", stress on the first syllable.
4. Run: cd %s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" clips plan.json --batch 12 --image-role image_references --video-role video_references and fix every problem until it prints OK and writes args/clips-K.json.
5. The user approves prices on the web page, not here. When a check asks for quotes, the plan screen or plan_shown: get each quote with estimate_video_cost / estimate_image_cost (send the quote file's params as given), save plan_quotes, and write plan_shown {"sha": "<the PLAN SHA check.py prints>", "mode": "auto", "user_words": "Approved on the OmniMuse Short Drama Studio web page"}, then run the check again. Run check.py price when a file asks for it.
6. Never send anything to be generated.
7. Stay inside this step. Never run vision-test, frames, look, stage, fetch, sent or redo: the pictures and their safety looks are done. Never change scenes, lines, characters, locations, props, states or left_out in plan.json; write only clips[] and the fields a clips check asks for.
8. When check.py clips reports a problem that only a change to the plan of step 1 can fix (a problem in scenes[], characters[], locations[] or props[], or a protected person whose picture has no look), do not work around it: call finish at once with a summary that starts with "PLAN:" and quotes the problem.

Report progress with report_progress step "staging" when the clips are designed, "catalog" when the prompts are saved, "check" when check.py clips prints OK, then call finish.`, folder, item.AspectRatio, folder)
}

func (s *Service) updateShortDramaEpisode(projectID, userID string, n int, change func(*ShortDramaState, *model.ShortDramaProject)) {
	item, err := s.repo.ShortDramaProject(userID, projectID)
	if err != nil || item == nil {
		return
	}
	full := readShortDramaState(item)
	state := episodeView(full, n)
	if state.Episode == nil {
		return
	}
	change(&state, item)
	putEpisodeView(&full, n, state)
	if err := s.saveShortDramaState(item, full); err != nil {
		slog.Warn("short drama episode save failed", "project", projectID, "error", err)
	}
}

// StartShortDramaEpisodes 进入「剧集」：把图的 job id 写进 plan.json，让 agent 写每段的视频 prompt。
func (s *Service) StartShortDramaEpisodes(user *model.User, id string, n int) (ShortDramaProjectView, error) {
	if n < 1 {
		n = 1
	}
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	full := readShortDramaState(item)
	state := episodeView(full, n)
	if n > 1 && len(state.Plan) == 0 {
		return ShortDramaProjectView{}, BadAuthRequest(fmt.Sprintf("第 %d 集还没分析好", n))
	}
	if (n > 1 || item.Phase == "episodes") && state.Episode != nil && state.Episode.Status != "failed" {
		return shortDramaView(item), nil
	}
	if state.Cast == nil || state.Cast.Status != "ready" {
		return ShortDramaProjectView{}, BadAuthRequest("角色和场景还没准备好")
	}
	inEpisode := shortDramaPlanEntityIDs(state.Plan)
	for _, entity := range state.Cast.Entities {
		if entity.Words || (len(inEpisode) > 0 && !inEpisode[entity.Kind+":"+entity.ID]) {
			continue
		}
		gen := entity.Image
		if entity.Kind == "character" {
			gen = entity.Sheet
		}
		if gen == nil || gen.Status != "succeeded" {
			return ShortDramaProjectView{}, BadAuthRequest("还有角色或场景没生成好：" + entity.Name)
		}
	}
	state.Episode = &ShortDramaEpisode{Status: "planning", StartedAt: time.Now().UTC()}
	if n <= 1 {
		item.Phase = "episodes"
	}
	putEpisodeView(&full, n, state)
	if err := s.saveShortDramaState(item, full); err != nil {
		return ShortDramaProjectView{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), shortDramaAnalysisTimeout)
	shortDramaRuns.Store(shortDramaRunKey(item.ID, n), cancel)
	go func(projectID string, user model.User) {
		defer cancel()
		defer shortDramaRuns.Delete(shortDramaRunKey(projectID, n))
		s.runShortDramaClipsPlan(ctx, &user, projectID, n)
	}(item.ID, *user)
	return shortDramaView(item), nil
}

// shortDramaPlanJobs 是要写进 plan.json 的 job id：characters[].face/outfit/sheet、locations[].job、props[].job。
func (s *Service) shortDramaPlanJobs(user *model.User, cast *ShortDramaCast) map[string]map[string]string {
	resolve := func(gen *ShortDramaGen) string {
		if gen == nil || gen.Job == "" {
			return ""
		}
		id, err := s.ResolveWorkflowJobID(user, gen.Job)
		if err != nil {
			return ""
		}
		return id
	}
	out := map[string]map[string]string{}
	for _, entity := range cast.Entities {
		if entity.Words {
			continue
		}
		fields := map[string]string{}
		if entity.Kind == "character" {
			if id := resolve(entity.Face); id != "" {
				fields["face"] = id
			}
			if id := resolve(entity.Outfit); id != "" {
				fields["outfit"] = id
			}
			if id := resolve(entity.Sheet); id != "" {
				fields["sheet"] = id
			}
		} else if id := resolve(entity.Image); id != "" {
			fields["job"] = id
		}
		out[entity.Kind+":"+entity.ID] = fields
	}
	return out
}

const shortDramaApplyJobsScript = `import json,sys
jobs=json.loads(sys.argv[1])
p=json.load(open('plan.json'))
for key,group in (('character','characters'),('location','locations'),('prop','props')):
    for e in p.get(group) or []:
        for f,v in (jobs.get(key+':'+str(e.get('id'))) or {}).items():
            e[f]=v
json.dump(p,open('plan.json','w'),ensure_ascii=False,indent=1)
print('jobs saved')
`

// ensureShortDramaFolder 沙盒被重置时，用资料库里存的剧本和 plan.json 把项目文件夹写回去。
func (s *Service) ensureShortDramaFolder(ctx context.Context, user *model.User, item *model.ShortDramaProject, n int, plan json.RawMessage) error {
	folder := shortDramaEpisodeFolder(item.ID, n)
	script := item.ScriptText
	if n > 1 {
		full := readShortDramaState(item)
		if slot := full.slot(n); slot != nil {
			script = slot.Script
		}
	}
	check, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fmt.Sprintf("test -s %s/plan.json && echo HAVE || echo MISSING", folder), TimeoutSeconds: 30})
	if err != nil {
		return err
	}
	if strings.Contains(check.Stdout, "HAVE") {
		return nil
	}
	if len(plan) == 0 {
		return errors.New("资料库里没有 plan.json")
	}
	files := []struct {
		name string
		data []byte
	}{{"script.user.txt", []byte(script)}, {"script.full.txt", []byte(item.ScriptText)}, {"plan.json", plan}}
	if view := episodeView(readShortDramaState(item), n); view.Analysis != nil && view.Analysis.ScriptTxt != "" {
		files = append(files, struct {
			name string
			data []byte
		}{"script.txt", []byte(view.Analysis.ScriptTxt)})
	}
	if _, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fmt.Sprintf("mkdir -p %s/args && rm -f %s/script.user.txt.b64 %s/plan.json.b64", folder, folder, folder), TimeoutSeconds: 30}); err != nil {
		return err
	}
	for _, file := range files {
		encoded := base64.StdEncoding.EncodeToString(file.data)
		for start := 0; start < len(encoded); start += 60000 {
			end := min(start+60000, len(encoded))
			if _, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fmt.Sprintf("printf '%%s' %s >> %s/%s.b64", encoded[start:end], folder, file.name), TimeoutSeconds: 30}); err != nil {
				return err
			}
		}
		res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fmt.Sprintf("cd %s && base64 -d %s.b64 > %s && rm -f %s.b64", folder, file.name, file.name, file.name), TimeoutSeconds: 30})
		if err != nil {
			return err
		}
		if res.ExitCode == nil || *res.ExitCode != 0 {
			return errors.New("写回 " + file.name + " 失败")
		}
	}
	return nil
}

func (s *Service) runShortDramaClipsPlan(ctx context.Context, user *model.User, projectID string, n int) {
	fail := func(message string) {
		s.updateShortDramaEpisode(projectID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			state.Episode.Status = "failed"
			state.Episode.Error = message
		})
	}
	defer func() {
		if r := recover(); r != nil {
			slog.Error("short drama clips panic", "project", projectID, "panic", r)
			fail("排分镜出错了，请重试")
		}
	}()
	item, err := s.repo.ShortDramaProject(user.ID, projectID)
	if err != nil || item == nil {
		return
	}
	state := episodeView(readShortDramaState(item), n)
	folder := shortDramaEpisodeFolder(projectID, n)
	if err := s.ensureShortDramaFolder(ctx, user, item, n, state.Plan); err != nil {
		fail("沙盒里的项目文件不见了，也没法写回：" + err.Error())
		return
	}
	jobs, _ := json.Marshal(s.shortDramaPlanJobs(user, state.Cast))
	script := base64.StdEncoding.EncodeToString([]byte(shortDramaApplyJobsScript))
	apply := fmt.Sprintf("cd %s && echo %s | base64 -d > /tmp/apply_jobs.py && python3 /tmp/apply_jobs.py %s", folder, script, shellQuote(string(jobs)))
	if res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: apply, TimeoutSeconds: 60}); err != nil || res.ExitCode == nil || *res.ExitCode != 0 || res.SandboxCreated {
		fail("沙盒里的项目文件不见了，请重新分析剧本")
		return
	}
	if err := s.runShortDramaLooks(ctx, user, projectID, n, folder, state); err != nil {
		if ctx.Err() == nil {
			fail("未成年角色的安全看图没有完成：" + err.Error())
		}
		return
	}
	manual, err := s.WorkflowInstructions("short-drama")
	if err != nil {
		fail("读不到 short-drama 说明书")
		return
	}
	planProblem := ""
	finished, failMessage := s.shortDramaAgentLoop(ctx, user, projectID, shortDramaAgentRun{
		Operation:    "short_drama_clips",
		Episode:      n,
		System:       shortDramaClipsPrompt(item, folder) + shortDramaManualHeader + manual.Content,
		First:        "Start. Write the clips.",
		Nudge:        "Nobody reads text here. Continue with the tools, and call finish once check.py clips prints OK and the request files are written.",
		StallRounds:  15,
		StallMessage: "排分镜一直卡在同一个地方，已经停下，免得继续花钱。请把这个情况告诉我们。",
		OnRound: func(round int) {
			s.updateShortDramaEpisode(projectID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) { state.Episode.Rounds = round })
		},
		OnFinish: func(summary string) {
			if strings.HasPrefix(strings.TrimSpace(summary), "PLAN:") {
				planProblem = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(summary), "PLAN:"))
			}
		},
	})
	if ctx.Err() != nil {
		return
	}
	if planProblem != "" {
		fail("剧本分析的结果有问题，排分镜停下了：" + firstRunes(planProblem, 300))
		return
	}
	if !finished {
		fail(firstNonEmptyString(failMessage, "排分镜没有在限定步数内完成，请重试"))
		return
	}
	raw, err := s.ReadSandboxFile(ctx, user, folder+"/plan.json", 4<<20)
	if err != nil || !json.Valid(raw) {
		fail("读不到 plan.json")
		return
	}
	requests := s.shortDramaClipRequests(ctx, user, folder)
	clips, title, synopsis := shortDramaClipsFromPlan(raw, requests)
	if len(clips) == 0 {
		fail("没有写出任何一段视频")
		return
	}
	episode := &ShortDramaEpisode{Settings: ShortDramaEpisodeSettings{}.normalized(), Clips: clips}
	s.priceShortDramaClips(ctx, user, episode)
	clips = episode.Clips
	s.updateShortDramaEpisode(projectID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		state.Plan = json.RawMessage(raw)
		state.Episode.Settings = state.Episode.Settings.normalized()
		state.Episode.Clips = clips
		state.Episode.Title = title
		state.Episode.Synopsis = synopsis
		state.Episode.Status = "planned"
	})
}

// shortDramaClipRequests 读 check.py clips 写好的请求：网页上由用户在按钮上确认价格，
// 所以直接读 args/.held/ 里等报价放行的那份；args/<名>.slots.json 写明每个请求是哪一段（clips.N.job）。
func (s *Service) shortDramaClipRequests(ctx context.Context, user *model.User, folder string) map[int]map[string]any {
	requests := map[int]map[string]any{}
	listing, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fmt.Sprintf("cd %s/args 2>/dev/null && ls .held/clips-*.json clips-*.json 2>/dev/null | grep -v -E '\\.(sent|slots|quote|quote-[0-9]+|price|unapproved|meta)\\.json$'", folder), TimeoutSeconds: 30})
	if err != nil {
		return requests
	}
	for _, name := range strings.Fields(listing.Stdout) {
		data, err := s.ReadSandboxFile(ctx, user, folder+"/args/"+name, 2<<20)
		if err != nil {
			continue
		}
		var file struct {
			Requests []WorkflowBatchItem `json:"requests"`
		}
		if json.Unmarshal(data, &file) != nil {
			continue
		}
		stem := strings.TrimSuffix(strings.TrimPrefix(name, ".held/"), ".json")
		var slots []string
		if raw, err := s.ReadSandboxFile(ctx, user, folder+"/args/"+stem+".slots.json", 1<<20); err == nil {
			_ = json.Unmarshal(raw, &slots)
		}
		for i, request := range file.Requests {
			n := request.Index
			if i < len(slots) {
				var clipN int
				if _, err := fmt.Sscanf(slots[i], "clips.%d.job", &clipN); err == nil && clipN > 0 {
					n = clipN
				}
			}
			if request.Params != nil {
				delete(request.Params, "get_cost")
				requests[n] = request.Params
			}
		}
	}
	return requests
}

func shortDramaClipsFromPlan(raw []byte, requests map[int]map[string]any) ([]ShortDramaClip, string, string) {
	var plan struct {
		Title      string           `json:"title"`
		Clips      []map[string]any `json:"clips"`
		Scenes     []map[string]any `json:"scenes"`
		Characters []map[string]any `json:"characters"`
		Locations  []map[string]any `json:"locations"`
		Props      []map[string]any `json:"props"`
	}
	if json.Unmarshal(raw, &plan) != nil {
		return nil, "", ""
	}
	places := map[string]string{}
	for _, l := range plan.Locations {
		places[planString(l["id"])] = firstNonEmptyString(planString(l["name"]), planString(l["id"]))
	}
	names := map[string]string{}
	for _, list := range [][]map[string]any{plan.Characters, plan.Locations, plan.Props} {
		for _, c := range list {
			names[planString(c["id"])] = firstNonEmptyString(planString(c["name"]), planString(c["id"]))
		}
	}
	sceneTitles := map[string]string{}
	for _, scene := range plan.Scenes {
		place := firstNonEmptyString(planString(scene["place"]), planString(scene["location"]))
		sceneTitles[planString(scene["id"])] = firstNonEmptyString(planString(scene["title"]), planString(scene["heading"]), places[place], place)
	}
	out := []ShortDramaClip{}
	for _, c := range plan.Clips {
		n, _ := c["n"].(float64)
		seconds, _ := c["seconds"].(float64)
		clip := ShortDramaClip{N: int(n), Scene: planString(c["scene"]), Seconds: seconds, Prompt: planString(c["prompt"])}
		if extends, ok := c["extends"].(float64); ok && extends > 0 {
			clip.Extends = int(extends)
		}
		clip.Title = firstNonEmptyString(planString(c["title"]), planString(c["summary"]), sceneTitles[clip.Scene])
		who, ok := c["references"].([]any)
		if !ok {
			who, ok = c["who"].([]any)
		}
		if ok {
			for _, w := range who {
				if name := names[planString(w)]; name != "" {
					clip.Cast = append(clip.Cast, name)
				}
			}
		}
		if params, ok := requests[clip.N]; ok {
			clip.Params = params
			if prompt := planString(params["prompt"]); prompt != "" {
				clip.Prompt = prompt
			}
			if duration, ok := params["duration"].(float64); ok && duration > 0 {
				clip.Seconds = duration
			}
		}
		out = append(out, clip)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].N < out[j].N })
	for i := 1; i < len(out); i++ {
		if out[i].Extends == 0 && out[i].Scene != "" && out[i].Scene == out[i-1].Scene {
			out[i].After = out[i-1].N
		}
	}
	return out, plan.Title, ""
}

type ShortDramaEpisodeAction struct {
	Episode int    `json:"episode,omitempty"`
	Model   string `json:"model,omitempty"`
	Quality string `json:"quality,omitempty"`
	Count   int    `json:"count,omitempty"`
	Action  string `json:"action"` // generate / regenerate / use / settings
	Clip    int    `json:"clip,omitempty"`
	Take    string `json:"take,omitempty"`
}

// ShortDramaEpisodeAct 生成或重拍片段，或把旧版本挑回来。
func (s *Service) ShortDramaEpisodeAct(ctx context.Context, user *model.User, id string, action ShortDramaEpisodeAction) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	n := max(action.Episode, 1)
	full := readShortDramaState(item)
	if action.Action == "replan" {
		return s.replanShortDramaEpisode(user, item, full, n)
	}
	state := episodeView(full, n)
	if state.Episode == nil || state.Episode.Status != "planned" {
		return ShortDramaProjectView{}, BadAuthRequest("分镜还没排好")
	}
	state.Episode.Settings = state.Episode.Settings.normalized()
	if action.Action == "settings" {
		next := state.Episode.Settings
		if action.Model != "" {
			if user.Role != model.UserRoleAdmin {
				return ShortDramaProjectView{}, Forbidden("需要管理员权限")
			}
			if _, ok := shortDramaVideoModels[action.Model]; !ok {
				return ShortDramaProjectView{}, BadAuthRequest("不认识的模型")
			}
			next.Model = action.Model
		}
		if action.Quality != "" {
			next.Quality = action.Quality
		}
		if action.Count != 0 {
			next.Count = action.Count
		}
		state.Episode.Settings = next.normalized()
	}
	missing := false
	for _, clip := range state.Episode.Clips {
		if clip.Params == nil && clip.Extends == 0 {
			missing = true
		}
	}
	if missing {
		requests := s.shortDramaClipRequests(ctx, user, shortDramaEpisodeFolder(item.ID, n))
		for i := range state.Episode.Clips {
			clip := &state.Episode.Clips[i]
			if params, ok := requests[clip.N]; ok && clip.Params == nil {
				clip.Params = params
				if duration, ok := params["duration"].(float64); ok && duration > 0 {
					clip.Seconds = duration
				}
			}
		}
		if raw := state.Plan; len(raw) > 0 {
			fresh, _, _ := shortDramaClipsFromPlan(raw, nil)
			for i := range state.Episode.Clips {
				for _, f := range fresh {
					if f.N == state.Episode.Clips[i].N && state.Episode.Clips[i].Title == "" {
						state.Episode.Clips[i].Title = f.Title
					}
				}
			}
		}
	}
	for i := range state.Episode.Clips {
		clip := &state.Episode.Clips[i]
		if action.Clip != 0 && clip.N != action.Clip {
			continue
		}
		switch action.Action {
		case "generate", "regenerate":
			if shortDramaGenBusy(clip.Take) || (clip.Params == nil && clip.Extends == 0) {
				continue
			}
			if action.Action == "generate" && clip.Take != nil && (clip.Take.Status == "succeeded" || clip.Take.Status == "waiting") {
				continue
			}
			if clip.Extends > 0 {
				if clip.Take != nil && len(clip.Take.Resources) > 0 {
					clip.TakeResources = append(clip.TakeResources, clip.Take.Resources[0])
				}
				clip.Extra = nil
				s.submitShortDramaLink(ctx, user, shortDramaEpisodeFolder(item.ID, n), state, clip)
				continue
			}
			if clip.After > 0 {
				if clip.Take != nil && len(clip.Take.Resources) > 0 {
					clip.TakeResources = append(clip.TakeResources, clip.Take.Resources[0])
				}
				s.submitShortDramaAfter(ctx, user, state, clip)
				continue
			}
			if clip.Take != nil && len(clip.Take.Resources) > 0 {
				clip.TakeResources = append(clip.TakeResources, clip.Take.Resources[0])
			}
			items := []WorkflowBatchItem{}
			for k := 0; k < state.Episode.Settings.Count; k++ {
				items = append(items, WorkflowBatchItem{Index: clip.N*10 + k, Params: withShortDramaVoices(shortDramaClipParams(clip.Params, state.Episode.Settings), state, clip.N)})
			}
			jobs := s.SubmitWorkflowBatch(ctx, user, "video", items)
			clip.Extra = nil
			for k, job := range jobs {
				gen := &ShortDramaGen{Job: job.JobID, Status: "queued"}
				if job.JobID == "" {
					gen = &ShortDramaGen{Status: "failed", Error: firstNonEmptyString(job.Error, "送出失败")}
				}
				if k == 0 {
					clip.Take = gen
				} else if job.JobID != "" {
					clip.Extra = append(clip.Extra, gen)
				}
			}
			if len(jobs) == 0 {
				clip.Take = &ShortDramaGen{Status: "failed", Error: "送出失败"}
			}
		case "use":
			for t, resource := range clip.TakeResources {
				if resource != action.Take {
					continue
				}
				if clip.Take != nil && len(clip.Take.Resources) > 0 {
					clip.TakeResources[t] = clip.Take.Resources[0]
				} else {
					clip.TakeResources = append(clip.TakeResources[:t], clip.TakeResources[t+1:]...)
				}
				clip.Take = &ShortDramaGen{Status: "succeeded", Resources: []string{resource}, Charged: true}
				break
			}
		}
	}
	if action.Action == "settings" || missing {
		s.priceShortDramaClips(ctx, user, state.Episode)
	}
	putEpisodeView(&full, n, state)
	if err := s.saveShortDramaState(item, full); err != nil {
		return ShortDramaProjectView{}, err
	}
	return s.ShortDramaProjectLive(ctx, user, item.ID)
}

// refreshShortDramaEpisode 读项目时更新还在生成的片段。
// upgradeShortDramaEpisode 补齐旧版排好的剧集：选项填默认值，缺的请求参数从沙盒读回来，再算每段价格。
func (s *Service) upgradeShortDramaEpisode(ctx context.Context, user *model.User, item *model.ShortDramaProject) {
	full := readShortDramaState(item)
	changed := false
	for _, n := range shortDramaEpisodeNumbers(full) {
		view := episodeView(full, n)
		if s.upgradeShortDramaEpisodeN(ctx, user, item, &view, n) {
			putEpisodeView(&full, n, view)
			changed = true
		}
	}
	if changed {
		_ = s.saveShortDramaState(item, full)
	}
}

func (s *Service) upgradeShortDramaEpisodeN(ctx context.Context, user *model.User, item *model.ShortDramaProject, state *ShortDramaState, n int) bool {
	episode := state.Episode
	if episode == nil || episode.Status != "planned" || len(episode.Clips) == 0 {
		return false
	}
	changed := false
	if next := episode.Settings.normalized(); next != episode.Settings {
		episode.Settings = next
		changed = true
	}
	missing := false
	for _, clip := range episode.Clips {
		if clip.Params == nil {
			missing = true
		}
	}
	if missing {
		folder := shortDramaEpisodeFolder(item.ID, n)
		raw, err := s.ReadSandboxFile(ctx, user, folder+"/plan.json", 4<<20)
		if err == nil && json.Valid(raw) {
			fresh, _, _ := shortDramaClipsFromPlan(raw, s.shortDramaClipRequests(ctx, user, folder))
			byN := map[int]ShortDramaClip{}
			for _, clip := range fresh {
				byN[clip.N] = clip
			}
			for i := range episode.Clips {
				clip := &episode.Clips[i]
				from, ok := byN[clip.N]
				if !ok {
					continue
				}
				if clip.Params == nil && from.Params != nil {
					clip.Params = from.Params
					changed = true
				}
				if clip.Title == "" && from.Title != "" {
					clip.Title = from.Title
					changed = true
				}
				if len(clip.Cast) == 0 && len(from.Cast) > 0 {
					clip.Cast = from.Cast
					changed = true
				}
			}
		}
	}
	if len(state.Plan) > 0 {
		fresh, _, _ := shortDramaClipsFromPlan(state.Plan, nil)
		for i := range episode.Clips {
			clip := &episode.Clips[i]
			for _, from := range fresh {
				if from.N == clip.N && len(clip.Cast) == 0 && len(from.Cast) > 0 {
					clip.Cast = from.Cast
					changed = true
				}
			}
		}
	}
	for _, clip := range episode.Clips {
		if (clip.Params != nil && clip.Cost == 0) || episode.MusicQuote == 0 {
			s.priceShortDramaClips(ctx, user, episode)
			changed = true
			break
		}
	}
	return changed
}

func (s *Service) refreshShortDramaEpisode(ctx context.Context, user *model.User, item *model.ShortDramaProject) {
	full := readShortDramaState(item)
	changed := false
	for _, n := range shortDramaEpisodeNumbers(full) {
		view := episodeView(full, n)
		if s.refreshShortDramaEpisodeN(ctx, user, item, &view) {
			putEpisodeView(&full, n, view)
			changed = true
		}
	}
	if changed {
		_ = s.saveShortDramaState(item, full)
	}
}

func (s *Service) refreshShortDramaEpisodeN(ctx context.Context, user *model.User, item *model.ShortDramaProject, state *ShortDramaState) bool {
	if state.Episode == nil {
		return false
	}
	changed := false
	for i := range state.Episode.Clips {
		clip := &state.Episode.Clips[i]
		for _, extra := range clip.Extra {
			if s.settleShortDramaJob(user, extra) {
				changed = true
			}
			if !shortDramaGenBusy(extra) {
				continue
			}
			statuses := s.WorkflowJobStatuses(ctx, user, []WorkflowJob{{Index: 0, JobID: extra.Job}})
			if len(statuses) == 0 || !statuses[0].Terminal {
				continue
			}
			extra.Status = "failed"
			if statuses[0].Status == "succeeded" {
				extra.Status = "succeeded"
				extra.Resources = s.shortDramaJobResources(ctx, user, extra.Job)
				clip.TakeResources = append(clip.TakeResources, extra.Resources...)
				if !extra.Charged {
					extra.Charged = true
					item.UsageMicrocredit += int64(statuses[0].Credits * 1_000_000)
				}
			}
			changed = true
		}
		gen := clip.Take
		if s.settleShortDramaJob(user, gen) {
			changed = true
		}
		if !shortDramaGenBusy(gen) {
			continue
		}
		statuses := s.WorkflowJobStatuses(ctx, user, []WorkflowJob{{Index: 0, JobID: gen.Job}})
		if len(statuses) == 0 {
			continue
		}
		status := statuses[0]
		next := status.Status
		if next == "pending" || next == "submitted" || next == "processing" {
			next = "running"
		}
		if status.Terminal && next != "succeeded" {
			next = "failed"
		}
		if next != gen.Status {
			gen.Status, gen.Results, gen.Error = next, status.Results, status.Error
			if next == "succeeded" {
				gen.Resources = s.shortDramaJobResources(ctx, user, gen.Job)
				if len(gen.Resources) > 0 {
					gen.Check = s.shortDramaProbeTake(ctx, user.ID, gen.Resources[0], item.AspectRatio, clip.Seconds)
				}
				if !gen.Charged {
					gen.Charged = true
					item.UsageMicrocredit += int64(status.Credits * 1_000_000)
				}
			}
			changed = true
		}
	}
	return changed
}

// replanShortDramaEpisode 用现有的角色和场景重新排每段分镜（旧项目缺生成参数、或想换分镜时）。
func (s *Service) replanShortDramaEpisode(user *model.User, item *model.ShortDramaProject, full ShortDramaState, n int) (ShortDramaProjectView, error) {
	state := episodeView(full, n)
	if state.Episode != nil {
		if state.Episode.Status == "planning" {
			return shortDramaView(item), nil
		}
		for _, clip := range state.Episode.Clips {
			if shortDramaGenBusy(clip.Take) {
				return ShortDramaProjectView{}, BadAuthRequest("还有片段在生成，等生成完再重新排分镜")
			}
			for _, extra := range clip.Extra {
				if shortDramaGenBusy(extra) {
					return ShortDramaProjectView{}, BadAuthRequest("还有片段在生成，等生成完再重新排分镜")
				}
			}
		}
	}
	if state.Cast == nil || state.Cast.Status != "ready" {
		return ShortDramaProjectView{}, BadAuthRequest("角色和场景还没准备好")
	}
	settings := ShortDramaEpisodeSettings{}.normalized()
	if state.Episode != nil {
		settings = state.Episode.Settings.normalized()
	}
	state.Episode = &ShortDramaEpisode{Status: "planning", StartedAt: time.Now().UTC(), Settings: settings}
	state.Edit = nil
	if n <= 1 {
		item.Phase = "episodes"
	}
	putEpisodeView(&full, n, state)
	if err := s.saveShortDramaState(item, full); err != nil {
		return ShortDramaProjectView{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), shortDramaAnalysisTimeout)
	shortDramaRuns.Store(shortDramaRunKey(item.ID, n), cancel)
	go func(projectID string, user model.User) {
		defer cancel()
		defer shortDramaRuns.Delete(shortDramaRunKey(projectID, n))
		s.runShortDramaClipsPlan(ctx, &user, projectID, n)
	}(item.ID, *user)
	return shortDramaView(item), nil
}
