package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"yingce/backend/internal/model"
)

// Short Drama Studio 的剧本分析：服务器上的 agent 照 short-drama 说明书（与 MCP /short-drama 同一份）
// 做第 1 步「plan」，在用户沙盒里写 plan.json 并跑 check.py，直到 plan 检查通过。

const (
	shortDramaAgentMaxRounds = 140
	// shortDramaAgentTextOnlyRounds 连续这么多轮只回文字（不用工具）就停下。
	shortDramaAgentTextOnlyRounds = 5
	// shortDramaEffort 是 Short Drama 每一步的思考程度（Claude 原生接口才生效）：品质靠 check.py 和服务器检查把关，
	// low 让 Sonnet 不再一轮先想两万 token。
	shortDramaEffort           = "low"
	shortDramaAgentToolOutMax  = 12000
	shortDramaAnalysisTimeout  = 40 * time.Minute
	shortDramaAgentCallTimeout = 6 * time.Minute
	// shortDramaLightModel：剧本分析、加一集、准备角色、Edit in chat 和剪辑都用 Haiku 5.5；片段规划用预设的 Sonnet。
	shortDramaLightModel = "haiku-5.5"
	// 每次 agent 跑（一次分析、一次剪辑）AI 费用的上限，US$3（micros）；到了就停，不再花。
	shortDramaAgentCostCapMicros = 3_000_000
)

type ShortDramaStep struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

type ShortDramaOverview struct {
	Teaser     string   `json:"teaser,omitempty"`
	Genre      string   `json:"genre,omitempty"`
	Tone       string   `json:"tone,omitempty"`
	Tropes     []string `json:"tropes,omitempty"`
	Setting    string   `json:"setting,omitempty"`
	TimePeriod string   `json:"timePeriod,omitempty"`
}

type ShortDramaAnalysis struct {
	Status   string             `json:"status"`
	Steps    []ShortDramaStep   `json:"steps"`
	Overview ShortDramaOverview `json:"overview"`
	Folder   string             `json:"folder,omitempty"`
	// ScriptTxt 是分析整理好的这一集 script.txt；沙盒换新时连同 plan.json 一起写回去（检查和排分镜都要用）。
	ScriptTxt  string     `json:"scriptTxt,omitempty"`
	Note       string     `json:"note,omitempty"`
	Error      string     `json:"error,omitempty"`
	Model      string     `json:"model,omitempty"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Rounds     int        `json:"rounds"`
}

type ShortDramaState struct {
	Analysis *ShortDramaAnalysis `json:"analysis,omitempty"`
	Cast     *ShortDramaCast     `json:"cast,omitempty"`
	Episode  *ShortDramaEpisode  `json:"episode,omitempty"`
	Chat     *ShortDramaChat     `json:"chat,omitempty"`
	Edit     *ShortDramaEdit     `json:"edit,omitempty"`
	Plan     json.RawMessage     `json:"plan,omitempty"`
	// Locale 是用户介面的语言（zh / en）：概要、简介、备注这些给用户看的字用这个语言写。
	Locale string `json:"locale,omitempty"`
	// Notice 是给用户看的一句提醒（例如剧本已经做完了）。
	Notice string `json:"notice,omitempty"`
	// LocalizedTo 是已写好的字最近一次翻成的语言；跟 Locale 不同就在背景再翻一次。
	LocalizedTo string `json:"localizedTo,omitempty"`
	// More 是第 2 集起的每一集。
	More []*ShortDramaEpisodeSlot `json:"more,omitempty"`
}

var shortDramaAnalysisSteps = []ShortDramaStep{
	{Key: "read", Label: "读完整个剧本"},
	{Key: "split", Label: "切成一集"},
	{Key: "scenes", Label: "找出每一场"},
	{Key: "staging", Label: "补上走位和细节"},
	{Key: "catalog", Label: "列出角色、地点和道具"},
	{Key: "check", Label: "检查计划"},
}

var shortDramaRuns sync.Map // projectID -> context.CancelFunc

// shortDramaPendingImages 暂存 agent 要看的图，这一轮工具结果之后以图片消息交给模型。
var shortDramaPendingImages sync.Map

func readShortDramaState(item *model.ShortDramaProject) ShortDramaState {
	var state ShortDramaState
	if strings.TrimSpace(item.StateJSON) != "" {
		_ = json.Unmarshal([]byte(item.StateJSON), &state)
	}
	return state
}

func (s *Service) saveShortDramaState(item *model.ShortDramaProject, state ShortDramaState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	item.StateJSON = string(raw)
	item.UpdatedAt = time.Now().UTC()
	return s.repo.SaveShortDramaProject(item)
}

// StartShortDramaAnalysis 开始分析剧本：锁住剧本、比例和画风，后台跑 agent。
func (s *Service) StartShortDramaAnalysis(user *model.User, id string) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	if item.Status == "analyzing" {
		return shortDramaView(item), nil
	}
	if item.Status != "draft" && item.Status != "analysis_failed" {
		return ShortDramaProjectView{}, BadAuthRequest("这个剧本已经分析过了")
	}
	if strings.TrimSpace(item.ScriptText) == "" {
		return ShortDramaProjectView{}, BadAuthRequest("剧本是空的")
	}
	if _, _, err := s.shortDramaAgentModel(); err != nil {
		return ShortDramaProjectView{}, err
	}
	steps := make([]ShortDramaStep, len(shortDramaAnalysisSteps))
	copy(steps, shortDramaAnalysisSteps)
	for i := range steps {
		steps[i].Status = "waiting"
	}
	steps[0].Status = "running"
	state := readShortDramaState(item)
	state.Analysis = &ShortDramaAnalysis{Status: "running", Steps: steps, StartedAt: time.Now().UTC()}
	state.Plan = nil
	item.Status = "analyzing"
	if err := s.saveShortDramaState(item, state); err != nil {
		return ShortDramaProjectView{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), shortDramaAnalysisTimeout)
	shortDramaRuns.Store(item.ID, cancel)
	go func(projectID string, user model.User) {
		defer cancel()
		defer shortDramaRuns.Delete(projectID)
		s.runShortDramaAnalysis(ctx, &user, projectID)
	}(item.ID, *user)
	return shortDramaView(item), nil
}

// StopShortDramaAnalysis 停止分析，项目回到可以重新分析的状态。
func (s *Service) StopShortDramaAnalysis(userID, id string) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(userID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	if cancel, ok := shortDramaRuns.Load(item.ID); ok {
		cancel.(context.CancelFunc)()
	}
	if item.Status == "analyzing" {
		state := readShortDramaState(item)
		if state.Analysis != nil {
			now := time.Now().UTC()
			state.Analysis.Status = "stopped"
			state.Analysis.FinishedAt = &now
		}
		item.Status = "analysis_failed"
		if err := s.saveShortDramaState(item, state); err != nil {
			return ShortDramaProjectView{}, err
		}
	}
	return shortDramaView(item), nil
}

// RecoverShortDramaRuns 在服务启动时把上次没跑完的分析标成中断，让用户可以重新开始。
func (s *Service) RecoverShortDramaRuns() {
	items, err := s.repo.ShortDramaProjectsByStatus("analyzing")
	if err != nil {
		return
	}
	for i := range items {
		item := &items[i]
		state := readShortDramaState(item)
		if state.Analysis != nil {
			now := time.Now().UTC()
			state.Analysis.Status = "failed"
			state.Analysis.Error = "服务重启，分析中断了，请重新分析"
			state.Analysis.FinishedAt = &now
		}
		item.Status = "analysis_failed"
		_ = s.saveShortDramaState(item, state)
	}
	if items, err := s.repo.ShortDramaProjectsByStatus("analyzed"); err == nil {
		for i := range items {
			item := &items[i]
			state := readShortDramaState(item)
			changed := false
			for _, slot := range state.More {
				if slot.Analysis != nil && slot.Analysis.Status == "running" {
					now := time.Now().UTC()
					slot.Analysis.Status, slot.Analysis.Error, slot.Analysis.FinishedAt = "failed", "服务重启，分析中断了，请重新分析", &now
					changed = true
				}
			}
			// 剪辑和排片段跑在后台，服务重启就停了：标成失败，按钮才不会一直灰着。
			for _, n := range shortDramaEpisodeNumbers(state) {
				view := episodeView(state, n)
				touched := false
				if view.Edit != nil && view.Edit.Status == "running" {
					view.Edit.Status, view.Edit.Error = "failed", "服务重启，剪辑中断了，请重新剪辑"
					touched = true
				}
				if view.Episode != nil && view.Episode.Status == "planning" {
					view.Episode.Status, view.Episode.Error = "failed", "服务重启，排片段中断了，请重新排"
					touched = true
				}
				if touched {
					putEpisodeView(&state, n, view)
					changed = true
				}
			}
			if changed {
				_ = s.saveShortDramaState(item, state)
			}
		}
	}
}

func (s *Service) updateShortDramaAnalysis(projectID, userID string, change func(*ShortDramaState, *model.ShortDramaProject)) {
	item, err := s.repo.ShortDramaProject(userID, projectID)
	if err != nil || item == nil {
		return
	}
	state := readShortDramaState(item)
	if state.Analysis == nil {
		return
	}
	change(&state, item)
	if err := s.saveShortDramaState(item, state); err != nil {
		slog.Warn("short drama state save failed", "project", projectID, "error", err)
	}
}

func (s *Service) failShortDramaAnalysis(projectID, userID, message string) {
	s.updateShortDramaAnalysis(projectID, userID, func(state *ShortDramaState, item *model.ShortDramaProject) {
		if state.Analysis.Status != "running" {
			return
		}
		now := time.Now().UTC()
		state.Analysis.Status = "failed"
		state.Analysis.Error = message
		state.Analysis.FinishedAt = &now
		item.Status = "analysis_failed"
	})
}

// shortDramaAgentModel 优先用 Claude Sonnet 5.5，其次其他 Sonnet / Opus。
func (s *Service) shortDramaAgentModel() (*model.ModelChannel, *model.ChannelModel, error) {
	channels, err := s.repo.SystemChannels(false)
	if err != nil {
		return nil, nil, err
	}
	rank := func(key string) int {
		key = strings.ToLower(key)
		switch {
		case strings.Contains(key, "sonnet-5-5"), strings.Contains(key, "sonnet-5.5"):
			return 0
		case strings.Contains(key, "sonnet"):
			return 1
		case strings.Contains(key, "opus"):
			return 2
		default:
			return 9
		}
	}
	var bestChannel *model.ModelChannel
	var bestModel *model.ChannelModel
	for index := range channels {
		channel := &channels[index]
		if !channel.Enabled || strings.TrimSpace(channel.BaseURL) == "" || strings.TrimSpace(channel.APIKey) == "" {
			continue
		}
		models, err := s.repo.ChannelModels(channel.ID, false)
		if err != nil {
			continue
		}
		for modelIndex := range models {
			candidate := &models[modelIndex]
			if !candidate.Enabled || candidate.Capability != "text" || rank(candidate.ModelKey) > 2 {
				continue
			}
			// 同一级的模型，排序在前的渠道优先（后台渠道排序可以决定走哪一家）。
			if bestModel == nil || rank(candidate.ModelKey) < rank(bestModel.ModelKey) || (rank(candidate.ModelKey) == rank(bestModel.ModelKey) && shortDramaChannelBefore(channel, bestChannel)) {
				bestChannel, bestModel = channel, candidate
			}
		}
	}
	if bestModel == nil {
		return nil, nil, BadAuthRequest("剧本分析还没有可用的 Claude 模型，请联系管理员")
	}
	return bestChannel, bestModel, nil
}

func shortDramaFolder(projectID string) string {
	id := strings.ToLower(projectID)
	if len(id) > 10 {
		id = id[:10]
	}
	return "~/short-drama/web-" + id
}

func shortDramaStyleKind(style string) string {
	switch style {
	case "anime", "painted_25d", "classic_2d", "painterly_2d":
		return "2D animation"
	case "furry", "classic_3d", "painterly_3d", "cgi", "noir_3d":
		return "3D animation"
	default:
		return "live action"
	}
}

func shortDramaAgentTools() []map[string]interface{} {
	tool := func(name, description string, properties map[string]any, required []string) map[string]interface{} {
		parameters := map[string]any{"type": "object", "properties": properties}
		if len(required) > 0 {
			parameters["required"] = required
		}
		return map[string]interface{}{"type": "function", "function": map[string]any{"name": name, "description": description, "parameters": parameters}}
	}
	return []map[string]interface{}{
		tool("sandbox_exec", "Run a bash command in the user's cloud Linux sandbox (/home/user). The short-drama scripts are at $HF_WORKFLOWS/short-drama/scripts. Write files with quoted heredocs. Foreground commands time out after timeout_seconds (max 120); for longer work set background true and poll the returned log and status files.", map[string]any{
			"command":         map[string]any{"type": "string"},
			"timeout_seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": 120},
			"background":      map[string]any{"type": "boolean"},
			"image_paths":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 4, "description": "Up to 4 PNG/JPEG files (512 KB in all) to look at, with a foreground command; they come back as images."},
		}, []string{"command"}),
		tool("wait_background", "Wait for a background sandbox command to finish without polling: give its status_path and log_path from the background result. Blocks up to max_seconds (default 600) and returns the status and the log's tail. Always use this instead of polling with sandbox_exec.", map[string]any{
			"status_path": map[string]any{"type": "string"},
			"log_path":    map[string]any{"type": "string"},
			"max_seconds": map[string]any{"type": "integer", "minimum": 10, "maximum": 900},
		}, []string{"status_path"}),
		tool("read_reference", "Read a file of the short-drama manual bundle, e.g. references/script.md, references/pictures.md, references/clips.md, references/styles.md.", map[string]any{
			"path": map[string]any{"type": "string"},
		}, []string{"path"}),
		tool("report_progress", "Tell the web page which step is done. step is one of read, split, scenes, staging, catalog, check. Give the overview with step read.", map[string]any{
			"step": map[string]any{"type": "string", "enum": []string{"read", "split", "scenes", "staging", "details", "catalog", "cast", "check"}},
			"note": map[string]any{"type": "string", "description": "One short line about what was decided (shown to the user)."},
			"overview": map[string]any{"type": "object", "properties": map[string]any{
				"teaser": map[string]any{"type": "string"}, "genre": map[string]any{"type": "string"}, "tone": map[string]any{"type": "string"},
				"tropes": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "setting": map[string]any{"type": "string"}, "time_period": map[string]any{"type": "string"},
			}},
		}, []string{"step"}),
		tool("estimate_video_cost", "Price one video request without making it: pass the quote file's params (or {\"ref\": \"sandbox:<path>#<pointer>\"}).", map[string]any{
			"params": map[string]any{"type": "object"},
		}, []string{"params"}),
		tool("estimate_image_cost", "Price one image request without making it: pass the quote file's params (or {\"ref\": \"sandbox:<path>#<pointer>\"}).", map[string]any{
			"params": map[string]any{"type": "object"},
		}, []string{"params"}),
		tool("generate_music", "Make the score's cues with ElevenLabs Music v2.5 (paid with the user's credits) and save each take in the edit's work folder as music/edit/<id>.mp3. One call for all cues; it blocks until they are made.", map[string]any{
			"cues": map[string]any{"type": "array", "maxItems": 10, "items": map[string]any{"type": "object", "properties": map[string]any{
				"id":      map[string]any{"type": "string", "description": "m1, m2, ..."},
				"prompt":  map[string]any{"type": "string", "description": "the cue's prompt (music.md, section 3), with its length in seconds written in it"},
				"seconds": map[string]any{"type": "number", "description": "the cue's span plus 2 seconds, 3 to 300"},
			}, "required": []string{"id", "prompt", "seconds"}}},
		}, []string{"cues"}),
		tool("finish", "Call once your task is done and the step check was reported.", map[string]any{
			"summary": map[string]any{"type": "string"},
		}, nil),
	}
}

func clipAgentToolOutput(text string) string {
	if len(text) <= shortDramaAgentToolOutMax {
		return text
	}
	return "…(earlier output cut)\n" + text[len(text)-shortDramaAgentToolOutMax:]
}

func (s *Service) runShortDramaAnalysis(ctx context.Context, user *model.User, projectID string) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("short drama analysis panic", "project", projectID, "panic", r)
			s.failShortDramaAnalysis(projectID, user.ID, "分析出错了，请重新分析")
		}
	}()
	item, err := s.repo.ShortDramaProject(user.ID, projectID)
	if err != nil || item == nil {
		return
	}
	folder := shortDramaFolder(projectID)
	if _, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: "mkdir -p " + shellPath(folder), TimeoutSeconds: 60}); err != nil {
		s.failShortDramaAnalysis(projectID, user.ID, "沙盒开不起来："+err.Error())
		return
	}
	if err := s.writeSandboxText(ctx, user, folder+"/script.user.txt", item.ScriptText); err != nil {
		s.failShortDramaAnalysis(projectID, user.ID, "剧本写不进沙盒："+err.Error())
		return
	}
	saved, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fmt.Sprintf(`cd %s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" script-save script.user.txt`, shellPath(folder)), TimeoutSeconds: 60})
	if err != nil || saved == nil || !strings.Contains(saved.Stdout, "SAVED") {
		s.failShortDramaAnalysis(projectID, user.ID, "存剧本失败")
		return
	}
	// 剧集设定（Higgs 的 series bible）：一次便宜模型调用，跟做计划同时进行。
	go func() {
		overview, err := s.shortDramaOverviewFromScript(ctx, user, item.ScriptText, shortDramaNoteLanguage(item))
		s.updateShortDramaAnalysis(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			if err == nil {
				state.Analysis.Overview = overview
			}
			for i := range state.Analysis.Steps {
				if state.Analysis.Steps[i].Key == "read" {
					state.Analysis.Steps[i].Status = "done"
				}
			}
		})
	}()
	manual, err := s.shortDramaPlanManual(false)
	if err != nil {
		s.failShortDramaAnalysis(projectID, user.ID, "读不到 short-drama 说明书："+err.Error())
		return
	}
	modelKey := shortDramaLightModel
	s.updateShortDramaAnalysis(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		state.Analysis.Folder = folder
		state.Analysis.Model = modelKey
	})
	system := shortDramaPlanPromptV2(item, folder, saved.Stdout) + manual
	finished, failMessage := s.shortDramaAgentLoop(ctx, user, projectID, shortDramaAgentRun{
		Operation:   "short_drama_analysis",
		Prefer:      shortDramaLightModel,
		StallRounds: 25,
		System:      system,
		First:       "Start at stage 1.",
		Nudge:       "Nobody reads text here. Continue with the tools, and call finish once check.py plan prints OK.",
		FinishCheck: s.shortDramaPlanFinishCheck(ctx, user, folder, false),
		OnRound: func(round int) {
			s.updateShortDramaAnalysis(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
				state.Analysis.Rounds = round
			})
		},
	})
	if ctx.Err() != nil {
		return
	}
	if !finished {
		s.failShortDramaAnalysis(projectID, user.ID, firstNonEmptyString(failMessage, "分析没有在限定步数内完成，请重新分析"))
		return
	}
	raw, err := s.ReadSandboxFile(ctx, user, folder+"/plan.json", 4<<20)
	if err != nil || !json.Valid(raw) {
		s.failShortDramaAnalysis(projectID, user.ID, "读不到分析结果 plan.json")
		return
	}
	scriptTxt, _ := s.ReadSandboxFile(ctx, user, folder+"/script.txt", 4<<20)
	s.updateShortDramaAnalysis(projectID, user.ID, func(state *ShortDramaState, item *model.ShortDramaProject) {
		now := time.Now().UTC()
		state.Plan = json.RawMessage(raw)
		state.Analysis.ScriptTxt = string(scriptTxt)
		state.Analysis.Status = "completed"
		state.Analysis.FinishedAt = &now
		for i := range state.Analysis.Steps {
			state.Analysis.Steps[i].Status = "done"
		}
		item.Status = "analyzed"
		var plan struct {
			Title string `json:"title"`
		}
		if json.Unmarshal(raw, &plan) == nil && strings.TrimSpace(plan.Title) != "" {
			item.Title = strings.TrimSpace(plan.Title)
		}
	})
}

func (s *Service) runShortDramaTool(ctx context.Context, user *model.User, projectID string, episode int, name, arguments string) (string, bool) {
	switch name {
	case "sandbox_exec":
		var in struct {
			Command        string   `json:"command"`
			TimeoutSeconds int      `json:"timeout_seconds"`
			Background     bool     `json:"background"`
			ImagePaths     []string `json:"image_paths"`
		}
		if err := json.Unmarshal([]byte(arguments), &in); err != nil || strings.TrimSpace(in.Command) == "" {
			return "error: command is required", false
		}
		res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: in.Command, TimeoutSeconds: in.TimeoutSeconds, Background: in.Background, ImagePaths: in.ImagePaths})
		if err != nil {
			return "error: " + err.Error(), false
		}
		raw, _ := json.Marshal(res)
		if len(res.Images) > 0 {
			shortDramaPendingImages.Store(shortDramaRunKey(projectID, episode), res.Images)
			return string(raw) + "\n(the images follow in the next message)", false
		}
		return string(raw), false
	case "generate_music":
		return s.shortDramaGenerateMusic(ctx, user, projectID, episode, arguments), false
	case "wait_background":
		var in struct {
			StatusPath string `json:"status_path"`
			LogPath    string `json:"log_path"`
			MaxSeconds int    `json:"max_seconds"`
		}
		if err := json.Unmarshal([]byte(arguments), &in); err != nil || strings.TrimSpace(in.StatusPath) == "" {
			return "error: status_path is required", false
		}
		if in.MaxSeconds <= 0 || in.MaxSeconds > 900 {
			in.MaxSeconds = 600
		}
		deadline := time.Now().Add(time.Duration(in.MaxSeconds) * time.Second)
		status := ""
		for time.Now().Before(deadline) {
			res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: "cat " + shellQuote(in.StatusPath) + " 2>/dev/null", TimeoutSeconds: 20})
			if err != nil {
				return "error: " + err.Error(), false
			}
			if status = strings.TrimSpace(res.Stdout); status != "" && status != "running" {
				break
			}
			select {
			case <-ctx.Done():
				return "error: stopped", false
			case <-time.After(8 * time.Second):
			}
		}
		tail := ""
		if in.LogPath != "" {
			if res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: "tail -c 4000 " + shellQuote(in.LogPath) + " 2>/dev/null", TimeoutSeconds: 20}); err == nil {
				tail = res.Stdout
			}
		}
		if status == "" || status == "running" {
			return "still running after " + fmt.Sprint(in.MaxSeconds) + "s; call wait_background again. log tail: " + tail, false
		}
		return "status: " + status + ". log tail: " + tail, false
	case "read_reference":
		var in struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal([]byte(arguments), &in); err != nil {
			return "error: path is required", false
		}
		file, err := s.WorkflowBundleFile("short-drama", strings.TrimSpace(in.Path), false)
		if err != nil {
			return "error: " + err.Error(), false
		}
		if file.Kind != "file" {
			raw, _ := json.Marshal(file)
			return string(raw), false
		}
		return file.Content, false
	case "report_progress":
		var in struct {
			Step     string `json:"step"`
			Note     string `json:"note"`
			Overview *struct {
				Teaser     string   `json:"teaser"`
				Genre      string   `json:"genre"`
				Tone       string   `json:"tone"`
				Tropes     []string `json:"tropes"`
				Setting    string   `json:"setting"`
				TimePeriod string   `json:"time_period"`
			} `json:"overview"`
		}
		if err := json.Unmarshal([]byte(arguments), &in); err != nil {
			return "error: " + err.Error(), false
		}
		if episode > 1 {
			s.updateShortDramaSlot(projectID, user.ID, episode, func(_ *ShortDramaState, slot *ShortDramaEpisodeSlot, _ *model.ShortDramaProject) {
				if slot.Analysis == nil {
					return
				}
				index := -1
				for i, step := range slot.Analysis.Steps {
					if step.Key == in.Step {
						index = i
					}
				}
				if index < 0 {
					return
				}
				for i := range slot.Analysis.Steps {
					switch {
					case i <= index:
						slot.Analysis.Steps[i].Status = "done"
					case i == index+1:
						slot.Analysis.Steps[i].Status = "running"
					}
				}
				if note := strings.TrimSpace(in.Note); note != "" {
					slot.Analysis.Note = note
				}
			})
			return "ok", false
		}
		if in.Step == "read" && (in.Overview == nil || strings.TrimSpace(in.Overview.Teaser) == "") {
			return "error: the read step needs the overview: {teaser (two sentences for a viewer), genre, tone, tropes, setting, time_period}, in the language the instructions name. Call report_progress again with it.", false
		}
		s.updateShortDramaAnalysis(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			index := -1
			for i, step := range state.Analysis.Steps {
				if step.Key == in.Step {
					index = i
				}
			}
			if index < 0 {
				return
			}
			for i := range state.Analysis.Steps {
				switch {
				case i <= index:
					state.Analysis.Steps[i].Status = "done"
				case i == index+1:
					state.Analysis.Steps[i].Status = "running"
				}
			}
			if note := strings.TrimSpace(in.Note); note != "" {
				state.Analysis.Note = note
			}
			if in.Overview != nil {
				state.Analysis.Overview = ShortDramaOverview{Teaser: in.Overview.Teaser, Genre: in.Overview.Genre, Tone: in.Overview.Tone, Tropes: in.Overview.Tropes, Setting: in.Overview.Setting, TimePeriod: in.Overview.TimePeriod}
			}
		})
		return "ok", false
	case "estimate_video_cost", "estimate_image_cost":
		var in struct {
			Params map[string]any `json:"params"`
		}
		if err := json.Unmarshal([]byte(arguments), &in); err != nil || in.Params == nil {
			return "error: params is required", false
		}
		kind := strings.TrimSuffix(strings.TrimPrefix(name, "estimate_"), "_cost")
		res, err := s.EstimateWorkflowCost(ctx, user, kind, in.Params)
		if err != nil {
			return "error: " + err.Error(), false
		}
		raw, _ := json.Marshal(res)
		return string(raw), false
	case "finish":
		return "ok", true
	default:
		return "error: unknown tool " + name, false
	}
}

type shortDramaAgentRun struct {
	Operation string
	System    string
	First     string
	Nudge     string
	OnRound   func(round int)
	// Prefer 指定模型（模型名里含这段字）；空的用默认的 Claude Sonnet。
	Prefer string
	// Episode 是这次跑的集数（0/1 是第 1 集）。
	Episode int
	// OnFinish 收到 finish 的 summary。
	OnFinish func(summary string)
	// FinishCheck 在 agent 叫 finish 时跑；回非空字串就不让它结束，把字串当工具结果还给它。
	FinishCheck func() string
	// AllowNoStory：agent 读完判断这段没有可以拍的剧情时，finish 的 summary 写 NO_STORY 就能结束，不跑 FinishCheck。
	AllowNoStory bool
	// StallRounds 大于 0 时：连续这么多轮都没有 report_progress（没往下一步走），就停下回报，不再一直绕。
	StallRounds int
	// StallMessage 卡住停下时给用户看的话；空的用分析那一步的说法。
	StallMessage string
}

// shortDramaDropOldImages 只留最后一则图片消息里的图，较早的图换成一行字，免得每一轮都重送。
func shortDramaDropOldImages(messages []map[string]interface{}) {
	last := -1
	for i, message := range messages {
		if parts, ok := message["content"].([]interface{}); ok {
			for _, part := range parts {
				if block, _ := part.(map[string]interface{}); block["type"] == "image_url" {
					last = i
				}
			}
		}
	}
	for i, message := range messages {
		parts, ok := message["content"].([]interface{})
		if !ok || i == last {
			continue
		}
		kept := make([]interface{}, 0, len(parts))
		dropped := false
		for _, part := range parts {
			if block, _ := part.(map[string]interface{}); block["type"] == "image_url" {
				dropped = true
				continue
			}
			kept = append(kept, part)
		}
		if dropped {
			kept = append(kept, map[string]interface{}{"type": "text", "text": "(these images were shown earlier and are no longer attached)"})
			message["content"] = kept
		}
	}
}

func (s *Service) shortDramaAgentModelKey() (string, error) {
	_, channelModel, err := s.shortDramaAgentModel()
	if err != nil {
		return "", err
	}
	return channelModel.ModelKey, nil
}

// shortDramaAgentLoop 跑一次带工具的 agent 对话，直到它调用 finish；返回是否完成和失败原因。
func (s *Service) shortDramaAgentLoop(ctx context.Context, user *model.User, projectID string, run shortDramaAgentRun) (bool, string) {
	channel, channelModel, err := s.shortDramaAgentModel()
	if run.Prefer != "" {
		channel, channelModel, err = s.shortDramaPreferredModel(run.Prefer)
	}
	if err == nil {
		shortDramaUsedModels.Store(shortDramaRunKey(projectID, run.Episode)+":"+run.Operation, channelModel.ModelKey)
	}
	if err != nil {
		return false, err.Error()
	}
	config, err := s.resolveProviderConfig(providerConfig{ChannelID: channel.ID, ChannelModelKey: channelModel.ModelKey})
	if err != nil {
		return false, err.Error()
	}
	messages := []map[string]interface{}{{"role": "user", "content": run.First}}
	stream := true
	lastProgress := 0
	textOnly := 0
	spent := &atomic.Int64{}
	for round := 0; round < shortDramaAgentMaxRounds; round++ {
		if ctx.Err() != nil {
			return false, ""
		}
		if cost := spent.Load(); cost >= shortDramaAgentCostCapMicros {
			slog.Warn("short drama agent cost cap", "project", projectID, "operation", run.Operation, "episode", run.Episode, "round", round, "cost_micros", cost)
			return false, shortDramaAgentCostCapMessage
		}
		if run.StallRounds > 0 && round-lastProgress >= run.StallRounds {
			slog.Warn("short drama agent stalled", "project", projectID, "operation", run.Operation, "episode", run.Episode, "round", round)
			return false, firstNonEmptyString(run.StallMessage, "这一部分一直找不到可以拍的剧情，已经停下。请确认剧本这里有场景和台词。")
		}
		shortDramaDropOldImages(messages)
		callCtx, cancel := context.WithTimeout(ctx, shortDramaAgentCallTimeout)
		callCtx = context.WithValue(callCtx, providerAnalyticsKey{}, providerAnalyticsContext{
			Service: s, Billing: s.taskBilling(), UserID: user.ID, ChannelID: channel.ID, Capability: "text",
			Operation: run.Operation, Model: channelModel.ModelKey, ProxyURL: channel.ProxyURL, CostSink: spent,
		})
		callCtx = withProtocolRegistry(callCtx, s.protocolRegistry())
		canonical := &canonicalAgentRequest{Messages: messages, Tools: shortDramaAgentTools(), ToolChoice: "auto", SystemPrompt: run.System, PromptCacheKey: strings.ReplaceAll(run.Operation, "_", "-"), Effort: shortDramaEffort}
		result, err := runAgentToolTask(callCtx, canvasGenerationInput{
			Mode: "text", Config: config, Metadata: map[string]interface{}{},
			AgentRequests: &agentToolRequests{Canonical: canonical},
			TextOptions:   canvasTextOptions{Stream: &stream, MaxOutputTokens: 32000},
		})
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return false, ""
			}
			slog.Warn("short drama agent model call failed", "project", projectID, "operation", run.Operation, "round", round, "error", err)
			return false, "AI 模型暂时出错，请稍后重试"
		}
		text, _ := result["text"].(string)
		calls := helpAssistantCalls(result["toolCalls"])
		if len(calls) == 0 {
			// 连续几轮只回文字、不用工具，多半是它卡住了在解释为什么做不下去：停下来，把它说的话给用户看，不再一直催。
			if textOnly++; textOnly >= shortDramaAgentTextOnlyRounds {
				slog.Warn("short drama agent only talks", "project", projectID, "operation", run.Operation, "episode", run.Episode, "round", round)
				return false, "AI 卡住了，已经停下：" + firstRunes(strings.TrimSpace(text), 400)
			}
			messages = append(messages, map[string]interface{}{"role": "assistant", "content": text})
			messages = append(messages, map[string]interface{}{"role": "user", "content": run.Nudge})
			continue
		}
		textOnly = 0
		assistant := map[string]interface{}{"role": "assistant", "content": text}
		toolCalls := make([]interface{}, 0, len(calls))
		for _, call := range calls {
			toolCalls = append(toolCalls, map[string]interface{}{"id": call.ID, "type": "function", "function": map[string]interface{}{"name": call.Function.Name, "arguments": call.Function.Arguments}})
		}
		assistant["tool_calls"] = toolCalls
		messages = append(messages, assistant)
		finished := false
		for _, call := range calls {
			output, done := s.runShortDramaTool(ctx, user, projectID, run.Episode, call.Function.Name, call.Function.Arguments)
			if call.Function.Name == "report_progress" && strings.HasPrefix(output, "ok") {
				lastProgress = round
			}
			noStory := false
			if done && run.AllowNoStory {
				var fin struct {
					Summary string `json:"summary"`
				}
				_ = json.Unmarshal([]byte(call.Function.Arguments), &fin)
				noStory = strings.TrimSpace(fin.Summary) == "NO_STORY"
			}
			if done && run.FinishCheck != nil && !noStory {
				if refused := run.FinishCheck(); refused != "" {
					output, done = refused, false
				}
			}
			if done {
				if run.OnFinish != nil {
					var fin struct {
						Summary string `json:"summary"`
					}
					_ = json.Unmarshal([]byte(call.Function.Arguments), &fin)
					run.OnFinish(fin.Summary)
				}
				finished = true
			}
			if call.Function.Name != "read_reference" {
				output = clipAgentToolOutput(output)
			}
			messages = append(messages, map[string]interface{}{"role": "tool", "tool_call_id": call.ID, "content": output})
		}
		if value, ok := shortDramaPendingImages.LoadAndDelete(shortDramaRunKey(projectID, run.Episode)); ok {
			parts := []interface{}{map[string]interface{}{"type": "text", "text": "The images you asked to look at:"}}
			for _, image := range value.([]SandboxImage) {
				parts = append(parts, map[string]interface{}{"type": "text", "text": image.Path}, map[string]interface{}{"type": "image_url", "image_url": map[string]interface{}{"url": "data:" + image.MIMEType + ";base64," + base64.StdEncoding.EncodeToString(image.Data)}})
			}
			messages = append(messages, map[string]interface{}{"role": "user", "content": parts})
		}
		if last := messages[len(messages)-1]; last["role"] == "tool" {
			// 每轮工具结果后接一则很短的 user 讯息：缓存标记要放在 user 讯息上才有效（RunningHub 实测），也留在对话里让下一轮前缀一致。
			messages = append(messages, map[string]interface{}{"role": "user", "content": "Continue."})
		}
		if run.OnRound != nil {
			run.OnRound(round + 1)
		}
		if finished {
			return true, ""
		}
	}
	return false, ""
}

const shortDramaAgentCostCapMessage = "这一步 AI 的用量到了上限（US$3），已经停下，不会再花钱。请稍后再试；一直这样请联络我们。"

const shortDramaManualHeader = "\n\n---\n\n# The Short Drama manual\n\n"

// shortDramaUsedModels 记下每个项目每一步最近用的模型（剪辑版本上显示）。
var shortDramaUsedModels sync.Map

// shortDramaPreferredModel 找模型名里含 prefer 的文字模型（排序在前的渠道优先）。
func (s *Service) shortDramaPreferredModel(prefer string) (*model.ModelChannel, *model.ChannelModel, error) {
	prefer = strings.ToLower(strings.TrimSpace(prefer))
	channels, err := s.repo.SystemChannels(false)
	if err != nil {
		return nil, nil, err
	}
	var bestChannel *model.ModelChannel
	var bestModel *model.ChannelModel
	for index := range channels {
		channel := &channels[index]
		if !channel.Enabled || strings.TrimSpace(channel.BaseURL) == "" || strings.TrimSpace(channel.APIKey) == "" {
			continue
		}
		models, err := s.repo.ChannelModels(channel.ID, false)
		if err != nil {
			continue
		}
		for modelIndex := range models {
			candidate := &models[modelIndex]
			if !candidate.Enabled || candidate.Capability != "text" || !strings.Contains(strings.ToLower(candidate.ModelKey), prefer) {
				continue
			}
			if bestModel == nil || shortDramaChannelBefore(channel, bestChannel) {
				bestChannel, bestModel = channel, candidate
			}
		}
	}
	if bestModel == nil {
		return nil, nil, BadAuthRequest("找不到模型：" + prefer)
	}
	return bestChannel, bestModel, nil
}

// shortDramaChannelBefore 决定同一个模型在两个渠道都有时走哪家：Short Drama 的 AI 固定先走 RunningHub LLM
// （有自动缓存、比较省），其次才看后台的渠道排序。渠道排序只拿来排模型选单，不再影响这里。
func shortDramaChannelBefore(a, b *model.ModelChannel) bool {
	preferred := func(c *model.ModelChannel) bool {
		return strings.Contains(strings.ToLower(c.BaseURL), "llm.runninghub.ai")
	}
	if preferred(a) != preferred(b) {
		return preferred(a)
	}
	return a.SortOrder < b.SortOrder
}
