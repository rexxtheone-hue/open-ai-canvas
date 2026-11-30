package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// Short Drama Studio 第 2 步「角色与场景」：agent 照说明书 pictures.md 写好每张图的 prompt，
// 网页上挑脸（Midjourney 一次 4 张）、做服装平铺图、设定图、场景和道具。

const (
	shortDramaFaceModel    = "MODEL_000250" // Midjourney V8.2：一次 4 张，给用户挑
	shortDramaOutfitModel  = "nano_banana_2_1"
	shortDramaPictureModel = "seedream_5_5"
)

type ShortDramaGen struct {
	Job     string   `json:"job,omitempty"`
	Status  string   `json:"status,omitempty"` // queued / running / succeeded / failed
	Results []string `json:"results,omitempty"`
	Error   string   `json:"error,omitempty"`
	Charged bool     `json:"charged,omitempty"`
	Media   string   `json:"media,omitempty"`   // 挑中的脸的素材 ID
	Picked  string   `json:"picked,omitempty"`  // 显示用，读项目时重新签名
	History []string `json:"history,omitempty"` // 显示用，读项目时重新签名
	// 素材 ID 才是永久的；网址带有效期，读项目时由 ID 重新签出。
	Resources        []string `json:"resources,omitempty"`
	HistoryResources []string `json:"historyResources,omitempty"`
	PendingPick      bool     `json:"pendingPick,omitempty"` // 在聊天里改的脸：做好后自动选用并重做设定图
	// Grid 是一张 2×2 的四宫格（同一个人另一个年龄的四个版本），做好后裁成 4 张给用户挑。
	Grid bool `json:"grid,omitempty"`
	// Check 是片段的文件检查（形状、长度、声音）发现的问题；空的表示没问题。
	Check string `json:"check,omitempty"`
}

type ShortDramaCastEntity struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"` // character / location / prop
	Name        string         `json:"name"`
	Role        string         `json:"role,omitempty"`
	Description string         `json:"description,omitempty"`
	Drawn       bool           `json:"drawn,omitempty"`
	Words       bool           `json:"words,omitempty"` // 只用文字描述、不出图的路人
	Prompts     map[string]any `json:"prompts,omitempty"`
	Face        *ShortDramaGen `json:"face,omitempty"`
	Outfit      *ShortDramaGen `json:"outfit,omitempty"`
	Sheet       *ShortDramaGen `json:"sheet,omitempty"`
	Image       *ShortDramaGen `json:"image,omitempty"`
	// Voice 是角色的声音（整部剧共用，做一次就好）。
	Voice *ShortDramaVoice `json:"voice,omitempty"`
	// Age 是剧本写的年龄（英文，放进脸的 prompt）；AgeOf 是同一个人上一个年龄的角色，要等它的脸选好再做这一个。
	Age   string `json:"age,omitempty"`
	AgeOf string `json:"ageOf,omitempty"`
	// Depicts 是道具或场景里看得到脸的角色（例如旧照片），等他们的脸选好再做。
	Depicts []string `json:"depicts,omitempty"`
	// Waiting 是已经按了生成、正在等谁的脸选好。
	Waiting string `json:"waiting,omitempty"`
	// VoiceFrom 是共用声音的那张卡（同一个人成年后只有一个声音），只在读项目时算出来。
	VoiceFrom string `json:"voiceFrom,omitempty"`
	// NoVoice 这个角色只在一段片段里说话，不用锁声音（读项目时算出来）。
	NoVoice bool `json:"noVoice,omitempty"`
}

type ShortDramaCast struct {
	Status     string                 `json:"status"` // preparing / ready / failed
	Error      string                 `json:"error,omitempty"`
	StartedAt  time.Time              `json:"startedAt"`
	Rounds     int                    `json:"rounds"`
	Entities   []ShortDramaCastEntity `json:"entities"`
	UpdatedAt  time.Time              `json:"updatedAt"`
	PromptNote string                 `json:"promptNote,omitempty"`
	// AgesFor 是读过年龄时的卡片数；卡片数变了就重读。
	AgesFor int `json:"agesFor,omitempty"`
}

func shortDramaPicturesPrompt(item *model.ShortDramaProject, folder string) string {
	return fmt.Sprintf(`You are running inside OmniMuse Short Drama Studio, a web app. There is no chat: nobody reads your text and nobody answers questions. Work only through the tools. This studio allows up to 10 character pictures in one episode, not 8: the manual's "at most 8 character pictures" reads as 10 here, and check.py keeps 10.

The plan for this film is done and checked: %s/plan.json (style_id %q, aspect ratio %s). The user pressed "Continue to cast" on the web page.

Your task now is ONLY to write the picture prompts, following the "Reference pictures" reference (read it first with read_reference references/pictures.md, and references/styles.md for the look's picture words):
1. Cast read and line-up check: fill every character's role, profile, wardrobe and voice; mark picture "sheet" or "words" as the reference says.
2. Write characters[].prompts (face, outfit, sheet; a drawn look: sheet only), locations[].prompt and props[].prompt exactly as the reference's templates say, and save them in plan.json.
3. Run: cd %s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" plan plan.json --script script.txt, then check.py pictures plan.json. Fix every problem it prints about a prompt, a profile or a wardrobe. When it stops only because the plan screen, the price or plan_shown is missing, that is expected here: do not write prices or plan_shown, and stop there.
4. Never send, price or generate anything.

Report progress with report_progress step "catalog" when the prompts are saved and "check" when the checks print no prompt problems, then call finish.`, folder, item.Style, item.AspectRatio, folder)
}

// StartShortDramaCast 进入「角色与场景」：后台让 agent 写好每张图的 prompt。
func (s *Service) StartShortDramaCast(user *model.User, id string) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	state := readShortDramaState(item)
	if item.Phase == "cast" && state.Cast != nil && state.Cast.Status != "failed" {
		return shortDramaView(item), nil
	}
	if item.Status != "analyzed" {
		return ShortDramaProjectView{}, BadAuthRequest("剧本还没分析完")
	}
	now := time.Now().UTC()
	state.Cast = &ShortDramaCast{Status: "preparing", StartedAt: now, UpdatedAt: now}
	item.Phase = "cast"
	if err := s.saveShortDramaState(item, state); err != nil {
		return ShortDramaProjectView{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), shortDramaAnalysisTimeout)
	shortDramaRuns.Store(item.ID, cancel)
	go func(projectID string, user model.User) {
		defer cancel()
		defer shortDramaRuns.Delete(projectID)
		s.runShortDramaCastPrompts(ctx, &user, projectID)
	}(item.ID, *user)
	return shortDramaView(item), nil
}

func (s *Service) updateShortDramaCast(projectID, userID string, change func(*ShortDramaState, *model.ShortDramaProject)) {
	item, err := s.repo.ShortDramaProject(userID, projectID)
	if err != nil || item == nil {
		return
	}
	state := readShortDramaState(item)
	if state.Cast == nil {
		return
	}
	change(&state, item)
	state.Cast.UpdatedAt = time.Now().UTC()
	if err := s.saveShortDramaState(item, state); err != nil {
		slog.Warn("short drama cast save failed", "project", projectID, "error", err)
	}
}

func (s *Service) runShortDramaCastPrompts(ctx context.Context, user *model.User, projectID string) {
	fail := func(message string) {
		s.updateShortDramaCast(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			state.Cast.Status = "failed"
			state.Cast.Error = message
		})
	}
	defer func() {
		if r := recover(); r != nil {
			slog.Error("short drama cast panic", "project", projectID, "panic", r)
			fail("准备角色出错了，请重试")
		}
	}()
	item, err := s.repo.ShortDramaProject(user.ID, projectID)
	if err != nil || item == nil {
		return
	}
	folder := shortDramaFolder(projectID)
	// 这里一集最多 10 个人有照片；不超过 10 人时，之前因为 8 人上限改成只用文字的人改回有照片，由 agent 补写 prompt。
	if _, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fmt.Sprintf(`cd %s && python3 -c 'import json;p=json.load(open("plan.json"));c=p.get("characters") or [];n=[x for x in c if x.get("picture")=="words"]
if 0<len(c)<=10 and n:
    [x.__setitem__("picture","sheet") for x in n];json.dump(p,open("plan.json","w"),ensure_ascii=False,indent=1);print("PICTURES",len(n))'`, shellPath(folder)), TimeoutSeconds: 30}); err != nil {
		slog.Warn("short drama picture cap reset failed", "project", projectID, "error", err)
	}
	manual, err := s.WorkflowInstructions("short-drama")
	if err != nil {
		fail("读不到 short-drama 说明书")
		return
	}
	finished, failMessage := s.shortDramaAgentLoop(ctx, user, projectID, shortDramaAgentRun{
		Operation: "short_drama_pictures",
		Prefer:    shortDramaLightModel,
		System:    shortDramaPicturesPrompt(item, folder) + shortDramaManualHeader + manual.Content,
		First:     "Start. Write the picture prompts.",
		Nudge:     "Nobody reads text here. Continue with the tools, and call finish once the prompts are saved and checked.",
		OnRound: func(round int) {
			s.updateShortDramaCast(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) { state.Cast.Rounds = round })
		},
	})
	if ctx.Err() != nil {
		return
	}
	if !finished {
		fail(firstNonEmptyString(failMessage, "准备角色没有在限定步数内完成，请重试"))
		return
	}
	raw, err := s.ReadSandboxFile(ctx, user, folder+"/plan.json", 4<<20)
	if err != nil || !json.Valid(raw) {
		fail("读不到 plan.json")
		return
	}
	entities, err := shortDramaCastFromPlan(raw, item.Style)
	if err != nil {
		fail(err.Error())
		return
	}
	s.updateShortDramaCast(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		state.Plan = json.RawMessage(raw)
		for _, slot := range state.More {
			if len(slot.Plan) > 0 {
				if more, err := shortDramaCastFromPlan(slot.Plan, item.Style); err == nil {
					entities = mergeShortDramaCast(entities, more)
				}
			}
		}
		state.Cast.Entities = carryShortDramaCast(state.Cast.Entities, entities)
	})
	if current, err := s.repo.ShortDramaProject(user.ID, projectID); err == nil && current != nil {
		people := shortDramaPlanPeople(readShortDramaState(current))
		if answer, err := s.readShortDramaAges(ctx, user, current.ScriptText, people); err == nil {
			s.updateShortDramaCast(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
				applyShortDramaAges(state.Cast.Entities, people, answer)
				state.Cast.AgesFor = len(state.Cast.Entities)
			})
		} else {
			slog.Warn("short drama ages failed", "project", projectID, "error", err)
		}
	}
	s.updateShortDramaCast(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		state.Cast.Status = "ready"
	})
}

func planString(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func shortDramaCastFromPlan(raw []byte, style string) ([]ShortDramaCastEntity, error) {
	var plan struct {
		Characters []map[string]any `json:"characters"`
		Locations  []map[string]any `json:"locations"`
		Props      []map[string]any `json:"props"`
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		return nil, fmt.Errorf("plan.json 格式不对")
	}
	drawn := shortDramaStyleKind(style) != "live action"
	out := []ShortDramaCastEntity{}
	for _, c := range plan.Characters {
		prompts, _ := c["prompts"].(map[string]any)
		entity := ShortDramaCastEntity{ID: planString(c["id"]), Kind: "character", Name: firstNonEmptyString(planString(c["name"]), planString(c["id"])), Role: planString(c["role"]), Drawn: drawn, Prompts: prompts}
		if age, ok := c["age"].(float64); ok && age > 0 {
			entity.Description = fmt.Sprintf("%d", int(age))
		}
		if wardrobe, ok := c["wardrobe"].([]any); ok {
			parts := []string{}
			for _, w := range wardrobe {
				if text := planString(w); text != "" {
					parts = append(parts, text)
				}
			}
			if len(parts) > 0 {
				entity.Description = strings.TrimSpace(strings.Join([]string{entity.Description, strings.Join(parts, ", ")}, " · "))
			}
		}
		entity.Description = strings.Trim(entity.Description, " ·")
		if planString(c["picture"]) == "words" {
			entity.Words = true
		}
		out = append(out, entity)
	}
	for _, group := range []struct {
		kind  string
		items []map[string]any
	}{{"location", plan.Locations}, {"prop", plan.Props}} {
		for _, l := range group.items {
			prompt := planString(l["prompt"])
			entity := ShortDramaCastEntity{ID: planString(l["id"]), Kind: group.kind, Name: firstNonEmptyString(planString(l["name"]), planString(l["id"])), Description: planString(l["look"])}
			if prompt != "" {
				entity.Prompts = map[string]any{"image": prompt}
			} else {
				entity.Words = true
			}
			out = append(out, entity)
		}
	}
	return out, nil
}

type ShortDramaCastAction struct {
	Entity   string `json:"entity"`
	Action   string `json:"action"` // faces / pick / sheet / image / all / voices / voice / voice_import
	Resource string `json:"resource,omitempty"`
	VoiceID  string `json:"voiceId,omitempty"`
}

func castPromptOf(entity *ShortDramaCastEntity, key string) string {
	if entity.Prompts == nil {
		return ""
	}
	return planString(entity.Prompts[key])
}

func (s *Service) submitShortDramaGen(ctx context.Context, user *model.User, params map[string]any) *ShortDramaGen {
	jobs := s.SubmitWorkflowBatch(ctx, user, "image", []WorkflowBatchItem{{Index: 0, Params: params}})
	if len(jobs) == 0 {
		return &ShortDramaGen{Status: "failed", Error: "送出失败"}
	}
	job := jobs[0]
	if job.JobID == "" {
		return &ShortDramaGen{Status: "failed", Error: firstNonEmptyString(job.Error, "送出失败")}
	}
	return &ShortDramaGen{Job: job.JobID, Status: "queued"}
}

// settleShortDramaJob 把排队用的 wq_ 编号换成真正的任务编号存起来；排队记录只在记忆体里，服务重启就找不回。
func (s *Service) settleShortDramaJob(user *model.User, gen *ShortDramaGen) bool {
	if gen == nil || !strings.HasPrefix(gen.Job, workflowQueuePrefix) {
		return false
	}
	id, err := s.ResolveWorkflowJobID(user, gen.Job)
	if err != nil || id == "" || id == gen.Job {
		return false
	}
	gen.Job = id
	return true
}

func shortDramaGenBusy(gen *ShortDramaGen) bool {
	return gen != nil && (gen.Status == "queued" || gen.Status == "running")
}

// ShortDramaCastAct 处理角色与场景卡片上的按钮。
func (s *Service) ShortDramaCastAct(ctx context.Context, user *model.User, id string, action ShortDramaCastAction) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	state := readShortDramaState(item)
	if state.Cast == nil || state.Cast.Status != "ready" {
		return ShortDramaProjectView{}, BadAuthRequest("角色和场景还在准备中")
	}
	switch action.Action {
	case "prompts":
		if err := s.redoShortDramaCastPrompts(user, item, state); err != nil {
			return ShortDramaProjectView{}, err
		}
		return shortDramaView(item), nil
	case "voices":
		if err := s.StartShortDramaVoices(ctx, user, item, action.Entity); err != nil {
			return ShortDramaProjectView{}, err
		}
		return s.ShortDramaProjectLive(ctx, user, item.ID)
	case "voice":
		if err := s.PickShortDramaVoice(ctx, user, item, action.Entity, strings.TrimSpace(action.VoiceID)); err != nil {
			return ShortDramaProjectView{}, err
		}
		return s.ShortDramaProjectLive(ctx, user, item.ID)
	case "voice_import":
		// 已经设计好的声音（例如测试时做的）直接放进候选，不用重新设计。
		voiceID := strings.TrimSpace(action.VoiceID)
		if voiceID == "" {
			return ShortDramaProjectView{}, BadAuthRequest("请给声音 ID")
		}
		imported := false
		for i := range state.Cast.Entities {
			entity := &state.Cast.Entities[i]
			if entity.ID != action.Entity || entity.Kind != "character" {
				continue
			}
			if entity.Voice == nil {
				entity.Voice = &ShortDramaVoice{}
			}
			entity.Voice.Candidates = append(entity.Voice.Candidates, ShortDramaVoiceCandidate{Status: "ready", VoiceID: voiceID, Preview: strings.TrimSpace(action.Resource)})
			imported = true
		}
		if !imported {
			return ShortDramaProjectView{}, BadAuthRequest("找不到这个角色")
		}
		if err := s.saveShortDramaState(item, state); err != nil {
			return ShortDramaProjectView{}, err
		}
		return s.ShortDramaProjectLive(ctx, user, item.ID)
	}
	targets := []int{}
	for i := range state.Cast.Entities {
		if action.Action == "all" || state.Cast.Entities[i].ID == action.Entity {
			targets = append(targets, i)
		}
	}
	if len(targets) == 0 {
		return ShortDramaProjectView{}, BadAuthRequest("找不到这个角色或场景")
	}
	for _, index := range targets {
		entity := &state.Cast.Entities[index]
		if entity.Words {
			continue
		}
		switch {
		case action.Action == "all":
			s.castGenerateNext(ctx, user, state.Cast.Entities, entity, false)
		case action.Action == "faces" && entity.Kind == "character" && !entity.Drawn:
			if shortDramaGenBusy(entity.Face) {
				continue
			}
			params, grid, waiting := shortDramaFaceRequest(state.Cast.Entities, entity)
			if params == nil {
				return ShortDramaProjectView{}, BadAuthRequest("请先选好 " + waiting + " 的脸，这个年龄要用那张脸来做")
			}
			history := []string{}
			if entity.Face != nil {
				history = append(append(history, entity.Face.HistoryResources...), entity.Face.Resources...)
			}
			entity.Face = s.submitShortDramaGen(ctx, user, params)
			entity.Face.HistoryResources = history
			entity.Face.Grid = grid
			entity.Sheet = nil
			entity.Waiting = ""
		case action.Action == "pick" && entity.Kind == "character":
			resource := strings.TrimSpace(action.Resource)
			if resource == "" || entity.Face == nil || !containsString(append(append([]string{}, entity.Face.Resources...), entity.Face.HistoryResources...), resource) {
				return ShortDramaProjectView{}, BadAuthRequest("请从候选的脸里挑一张")
			}
			entity.Face.Media = resource
			entity.Sheet = nil
			s.castGenerateNext(ctx, user, state.Cast.Entities, entity, true)
		case action.Action == "sheet" || action.Action == "image":
			s.castGenerateNext(ctx, user, state.Cast.Entities, entity, true)
		}
	}
	if err := s.saveShortDramaState(item, state); err != nil {
		return ShortDramaProjectView{}, err
	}
	return shortDramaView(item), nil
}

// castGenerateNext 送出这个卡片的下一步：脸 → 服装 → 设定图；场景和道具直接出图。
func (s *Service) castGenerateNext(ctx context.Context, user *model.User, entities []ShortDramaCastEntity, entity *ShortDramaCastEntity, redo bool) {
	if entity.Kind != "character" {
		if shortDramaGenBusy(entity.Image) || (entity.Image != nil && entity.Image.Status == "succeeded" && !redo) {
			return
		}
		medias, lead, waiting := shortDramaDepictedRefs(entities, entity)
		if waiting != "" {
			entity.Waiting = waiting
			return
		}
		entity.Waiting = ""
		history := []string{}
		if entity.Image != nil {
			history = append(append(history, entity.Image.HistoryResources...), entity.Image.Resources...)
		}
		params := map[string]any{"model": shortDramaPictureModel, "prompt": lead + castPromptOf(entity, "image"), "aspect_ratio": "16:9", "resolution": "2k"}
		if len(medias) > 0 {
			params["medias"] = medias
		}
		entity.Image = s.submitShortDramaGen(ctx, user, params)
		entity.Image.HistoryResources = history
		return
	}
	if entity.Drawn {
		if shortDramaGenBusy(entity.Sheet) || (entity.Sheet != nil && entity.Sheet.Status == "succeeded" && !redo) {
			return
		}
		entity.Sheet = s.submitShortDramaGen(ctx, user, map[string]any{"model": shortDramaPictureModel, "prompt": castPromptOf(entity, "sheet"), "aspect_ratio": "16:9", "resolution": "2k"})
		return
	}
	if entity.Face == nil || entity.Face.Media == "" {
		if entity.Face == nil && !redo {
			params, grid, waiting := shortDramaFaceRequest(entities, entity)
			if params == nil {
				entity.Waiting = waiting
				return
			}
			entity.Waiting = ""
			entity.Face = s.submitShortDramaGen(ctx, user, params)
			entity.Face.Grid = grid
		}
		return
	}
	if entity.Outfit == nil || entity.Outfit.Status == "failed" {
		entity.Outfit = s.submitShortDramaGen(ctx, user, map[string]any{"model": shortDramaOutfitModel, "prompt": castPromptOf(entity, "outfit"), "aspect_ratio": "3:4", "resolution": "2k"})
		return
	}
	if entity.Outfit.Status != "succeeded" || shortDramaGenBusy(entity.Sheet) {
		return
	}
	if entity.Sheet != nil && entity.Sheet.Status == "succeeded" && !redo {
		return
	}
	history := []string{}
	if entity.Sheet != nil {
		history = append(append(history, entity.Sheet.HistoryResources...), entity.Sheet.Resources...)
	}
	entity.Sheet = s.submitShortDramaGen(ctx, user, map[string]any{
		"model": shortDramaPictureModel, "prompt": castPromptOf(entity, "sheet"), "aspect_ratio": "16:9", "resolution": "2k",
		"medias": []any{map[string]any{"role": "image_references", "value": entity.Face.Media}, map[string]any{"role": "image_references", "value": entity.Outfit.Job}},
	})
	entity.Sheet.HistoryResources = history
}

// RefreshShortDramaCast 读项目时更新还在跑的图，并接着送服装和设定图。
func (s *Service) RefreshShortDramaCast(ctx context.Context, user *model.User, item *model.ShortDramaProject) {
	state := readShortDramaState(item)
	if state.Cast == nil || state.Cast.Status != "ready" {
		return
	}
	changed := false
	for i := range state.Cast.Entities {
		entity := &state.Cast.Entities[i]
		for _, gen := range []*ShortDramaGen{entity.Face, entity.Outfit, entity.Sheet, entity.Image} {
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
					if gen.Grid && len(gen.Resources) == 1 {
						if crops, err := s.shortDramaCropGrid(ctx, user, gen.Resources[0]); err == nil {
							gen.Resources = crops
						} else {
							slog.Warn("short drama grid crop failed", "project", item.ID, "error", err)
						}
					}
					if gen.PendingPick && len(gen.Resources) > 0 {
						gen.Media, gen.PendingPick = gen.Resources[0], false
					}
					if !gen.Charged {
						gen.Charged = true
						item.UsageMicrocredit += int64(status.Credits * 1_000_000)
					}
				}
				changed = true
			}
		}
		before, _ := json.Marshal(entity)
		if (entity.Kind == "character" && !entity.Drawn && entity.Face != nil && entity.Face.Media != "") || entity.Waiting != "" {
			s.castGenerateNext(ctx, user, state.Cast.Entities, entity, false)
		}
		after, _ := json.Marshal(entity)
		if string(before) != string(after) {
			changed = true
		}
	}
	if changed {
		state.Cast.UpdatedAt = time.Now().UTC()
		_ = s.saveShortDramaState(item, state)
	}
}

// ShortDramaProjectLive 读项目，顺便更新还在跑的图。
func (s *Service) ShortDramaProjectLive(ctx context.Context, user *model.User, id string) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	s.RefreshShortDramaCast(ctx, user, item)
	s.refreshShortDramaEpisode(ctx, user, item)
	s.upgradeShortDramaEpisode(ctx, user, item)
	s.releaseShortDramaLinks(user, item)
	s.fillShortDramaOverview(user, item)
	s.localizeShortDrama(user, item)
	s.ensureShortDramaAges(user, item)
	s.backfillShortDramaResources(ctx, user, item)
	view := shortDramaView(item)
	view.State = s.signShortDramaState(user, item)
	return view, nil
}

// shortDramaJobResources 取一个生成任务的输出素材 ID（永久），顺序与网址一致。
func (s *Service) shortDramaJobResources(ctx context.Context, user *model.User, job string) []string {
	realID, err := s.ResolveWorkflowJobID(user, job)
	if err != nil || realID == "" {
		return nil
	}
	generation, err := s.OpenAPIGeneration(ctx, user, realID)
	if err != nil || generation == nil {
		return nil
	}
	out := []string{}
	for _, output := range generation.Outputs {
		if output.ResourceID != "" {
			out = append(out, output.ResourceID)
		}
	}
	return out
}

func (s *Service) shortDramaResourceURLs(user *model.User, ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if url := s.shortDramaResourceURL(user.ID, id); url != "" {
			out = append(out, url)
		}
	}
	return out
}

// backfillShortDramaResources 补上旧资料没存的素材 ID（只存了网址的已完成任务）。
func (s *Service) backfillShortDramaResources(ctx context.Context, user *model.User, item *model.ShortDramaProject) {
	state := readShortDramaState(item)
	changed := false
	fill := func(gen *ShortDramaGen) {
		if gen == nil || gen.Status != "succeeded" || len(gen.Resources) > 0 || gen.Job == "" {
			return
		}
		if ids := s.shortDramaJobResources(ctx, user, gen.Job); len(ids) > 0 {
			gen.Resources = ids
			changed = true
		}
	}
	if state.Cast != nil {
		for i := range state.Cast.Entities {
			e := &state.Cast.Entities[i]
			for _, gen := range []*ShortDramaGen{e.Face, e.Outfit, e.Sheet, e.Image} {
				fill(gen)
			}
			if e.Face != nil && e.Face.Media != "" && !containsString(append(append([]string{}, e.Face.Resources...), e.Face.HistoryResources...), e.Face.Media) {
				if resourceID, ok := s.MediaResourceID(user, e.Face.Media); ok && resourceID != e.Face.Media {
					e.Face.Media = resourceID
					changed = true
				}
			}
		}
	}
	for _, n := range shortDramaEpisodeNumbers(state) {
		if episode := episodeView(state, n).Episode; episode != nil {
			for i := range episode.Clips {
				fill(episode.Clips[i].Take)
			}
		}
	}
	if changed {
		_ = s.saveShortDramaState(item, state)
	}
}

// signShortDramaState 把素材 ID 换成新签的网址给页面显示。
func (s *Service) signShortDramaState(user *model.User, item *model.ShortDramaProject) json.RawMessage {
	state := readShortDramaState(item)
	sign := func(gen *ShortDramaGen) {
		if gen == nil {
			return
		}
		if len(gen.Resources) > 0 {
			gen.Results = s.shortDramaResourceURLs(user, gen.Resources)
		}
		gen.History = s.shortDramaResourceURLs(user, gen.HistoryResources)
		if gen.Media != "" {
			gen.Picked = s.shortDramaResourceURL(user.ID, gen.Media)
		}
	}
	if state.Cast != nil {
		speaking := shortDramaSpeakingClips(state)
		for i := range state.Cast.Entities {
			e := &state.Cast.Entities[i]
			for _, gen := range []*ShortDramaGen{e.Face, e.Outfit, e.Sheet, e.Image} {
				sign(gen)
			}
			e.VoiceFrom, e.NoVoice = "", false
			if e.Kind == "character" {
				if owner := shortDramaVoiceOwner(state.Cast.Entities, e); owner != e {
					e.VoiceFrom = owner.ID
				}
				e.NoVoice = !shortDramaNeedsVoice(state.Cast.Entities, e, speaking)
			}
			if e.Voice != nil {
				for c := range e.Voice.Candidates {
					if e.Voice.Candidates[c].Preview != "" {
						e.Voice.Candidates[c].PreviewURL = s.shortDramaResourceURL(user.ID, e.Voice.Candidates[c].Preview)
					}
				}
				if e.Voice.Sample != "" {
					e.Voice.SampleURL = s.shortDramaResourceURL(user.ID, e.Voice.Sample)
				}
			}
		}
	}
	for _, n := range shortDramaEpisodeNumbers(state) {
		view := episodeView(state, n)
		if view.Episode != nil {
			for i := range view.Episode.Clips {
				clip := &view.Episode.Clips[i]
				sign(clip.Take)
				clip.Takes = s.shortDramaResourceURLs(user, clip.TakeResources)
			}
		}
		if view.Edit != nil {
			for i := range view.Edit.Films {
				view.Edit.Films[i].URL = s.shortDramaResourceURL(user.ID, view.Edit.Films[i].Resource)
			}
			if view.Edit.Export != nil {
				view.Edit.Export.URL = s.shortDramaResourceURL(user.ID, view.Edit.Export.Resource)
			}
		}
	}
	raw, _ := json.Marshal(state)
	return raw
}

// shortDramaResourceURL 签素材网址；过期时间对齐到 6 小时一格，网页每 3 秒轮询拿到的网址不变，
// 影片和图片才不会一直重新载入（画面跳动）。
func (s *Service) shortDramaResourceURL(userID, resourceID string) string {
	if resourceID == "" {
		return ""
	}
	resource, err := s.repo.ResourceForUser(userID, resourceID)
	if err != nil {
		return ""
	}
	url, err := s.PublicResourceURL(context.Background(), resource, time.Now().Truncate(6*time.Hour).Add(openAPIOutputURLTTL))
	if err != nil {
		return ""
	}
	return url
}

// carryShortDramaCast 重写 prompt 后，同一张卡片已经做好的图、声音和年龄关系照样留着；新卡片（例如原本只用文字的人）从头来。
func carryShortDramaCast(old, fresh []ShortDramaCastEntity) []ShortDramaCastEntity {
	for i := range fresh {
		prev := shortDramaEntityAt(old, fresh[i].Kind, fresh[i].ID)
		if prev == nil {
			continue
		}
		e := &fresh[i]
		e.Face, e.Outfit, e.Sheet, e.Image, e.Voice = prev.Face, prev.Outfit, prev.Sheet, prev.Image, prev.Voice
		e.Age, e.AgeOf, e.Depicts, e.Waiting = prev.Age, prev.AgeOf, prev.Depicts, prev.Waiting
	}
	return fresh
}

// redoShortDramaCastPrompts 重写角色和场景的 prompt（例如上限改了、原本只用文字的人要有图），已经做好的图不动。
func (s *Service) redoShortDramaCastPrompts(user *model.User, item *model.ShortDramaProject, state ShortDramaState) error {
	for _, e := range state.Cast.Entities {
		for _, gen := range []*ShortDramaGen{e.Face, e.Outfit, e.Sheet, e.Image} {
			if shortDramaGenBusy(gen) {
				return BadAuthRequest("还有图在生成，等做好再重写 prompt")
			}
		}
	}
	state.Cast.Status = "preparing"
	state.Cast.Error = ""
	state.Cast.AgesFor = 0
	state.Cast.StartedAt = time.Now().UTC()
	if err := s.saveShortDramaState(item, state); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), shortDramaAnalysisTimeout)
	shortDramaRuns.Store(item.ID, cancel)
	go func(projectID string, user model.User, plan json.RawMessage) {
		defer cancel()
		defer shortDramaRuns.Delete(projectID)
		current, err := s.repo.ShortDramaProject(user.ID, projectID)
		if err != nil || current == nil {
			return
		}
		if err := s.ensureShortDramaFolder(ctx, &user, current, 1, plan); err != nil {
			s.updateShortDramaCast(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
				state.Cast.Status, state.Cast.Error = "failed", "沙盒准备失败，请重试"
			})
			return
		}
		s.runShortDramaCastPrompts(ctx, &user, projectID)
	}(item.ID, *user, state.Plan)
	return nil
}
