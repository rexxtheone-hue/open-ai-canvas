package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/model"
)

// Short Drama Studio 右边的 Agent 栏（对应 Higgs 的 drama-producer）：用户用一句话改角色、场景或片段。
// 不花钱的改动（资料、prompt 文字）直接做；花钱的动作先出一张带价格的卡，用户批准才做。

type ShortDramaChatStep struct {
	Label string `json:"label"`
}

type ShortDramaChatAction struct {
	ID      string  `json:"id"`
	Kind    string  `json:"kind"`   // faces / edit_picture / sheet / image / clip
	Target  string  `json:"target"` // 角色/场景/道具 id，或片段编号
	Field   string  `json:"field,omitempty"`
	Title   string  `json:"title"`
	Detail  string  `json:"detail,omitempty"`
	Cost    float64 `json:"cost"`
	Status  string  `json:"status"` // pending / approved / stopped / done / failed
	Error   string  `json:"error,omitempty"`
	Payload string  `json:"payload,omitempty"`
}

type ShortDramaChatMessage struct {
	ID        string                `json:"id"`
	Role      string                `json:"role"` // user / assistant / note
	Text      string                `json:"text"`
	Entity    string                `json:"entity,omitempty"`
	Steps     []ShortDramaChatStep  `json:"steps,omitempty"`
	Action    *ShortDramaChatAction `json:"action,omitempty"`
	Seconds   int                   `json:"seconds,omitempty"`
	CreatedAt time.Time             `json:"createdAt"`
}

type ShortDramaChat struct {
	Running  bool                    `json:"running"`
	AutoRun  bool                    `json:"autoRun"`
	Messages []ShortDramaChatMessage `json:"messages"`
}

var shortDramaChatLocks sync.Map // projectID -> *sync.Mutex

func shortDramaChatLock(projectID string) *sync.Mutex {
	value, _ := shortDramaChatLocks.LoadOrStore(projectID, &sync.Mutex{})
	return value.(*sync.Mutex)
}

type ShortDramaChatInput struct {
	Text    string `json:"text"`
	Entity  string `json:"entity,omitempty"`
	Screen  string `json:"screen,omitempty"`
	AutoRun *bool  `json:"autoRun,omitempty"`
}

func (s *Service) updateShortDramaChat(projectID, userID string, change func(*ShortDramaState, *model.ShortDramaProject)) {
	lock := shortDramaChatLock(projectID)
	lock.Lock()
	defer lock.Unlock()
	item, err := s.repo.ShortDramaProject(userID, projectID)
	if err != nil || item == nil {
		return
	}
	state := readShortDramaState(item)
	if state.Chat == nil {
		state.Chat = &ShortDramaChat{}
	}
	change(&state, item)
	if len(state.Chat.Messages) > 200 {
		state.Chat.Messages = state.Chat.Messages[len(state.Chat.Messages)-200:]
	}
	if err := s.saveShortDramaState(item, state); err != nil {
		slog.Warn("short drama chat save failed", "project", projectID, "error", err)
	}
}

// ShortDramaChatSend 把用户的一句话加进对话，背景跑 agent 回答。
func (s *Service) ShortDramaChatSend(ctx context.Context, user *model.User, id string, input ShortDramaChatInput) (ShortDramaProjectView, error) {
	text := strings.TrimSpace(input.Text)
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	if text == "" && input.AutoRun == nil {
		return ShortDramaProjectView{}, BadAuthRequest("请输入内容")
	}
	if len([]rune(text)) > 4000 {
		return ShortDramaProjectView{}, BadAuthRequest("内容太长")
	}
	start := false
	s.updateShortDramaChat(item.ID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		if input.AutoRun != nil {
			state.Chat.AutoRun = *input.AutoRun
		}
		if text == "" {
			return
		}
		state.Chat.Messages = append(state.Chat.Messages, ShortDramaChatMessage{ID: newID(), Role: "user", Text: text, Entity: strings.TrimSpace(input.Entity), CreatedAt: time.Now().UTC()})
		if !state.Chat.Running {
			state.Chat.Running = true
			start = true
		}
	})
	if start {
		go s.runShortDramaChat(user, item.ID, strings.TrimSpace(input.Screen))
	}
	return s.ShortDramaProjectLive(ctx, user, item.ID)
}

func (s *Service) shortDramaChatSummary(item *model.ShortDramaProject) string {
	state := readShortDramaState(item)
	type entity struct {
		ID, Kind, Name, Description, Status string
	}
	out := map[string]any{"title": item.Title, "status": item.Status, "phase": item.Phase, "style": item.Style, "aspect_ratio": item.AspectRatio}
	if state.Cast != nil {
		list := []entity{}
		for _, e := range state.Cast.Entities {
			status := "not made"
			gen := e.Image
			if e.Kind == "character" {
				gen = e.Sheet
				if gen == nil && e.Face != nil && e.Face.Media == "" && e.Face.Status == "succeeded" {
					status = "waiting for a face pick"
				}
			}
			if gen != nil {
				status = gen.Status
			}
			if e.Words {
				status = "described in words"
			}
			list = append(list, entity{e.ID, e.Kind, e.Name, e.Description, status})
		}
		out["cast"] = list
	}
	episodes := []map[string]any{}
	for _, number := range shortDramaEpisodeNumbers(state) {
		view := episodeView(state, number)
		if view.Episode == nil {
			continue
		}
		clips := []map[string]any{}
		for _, c := range view.Episode.Clips {
			status := "not generated"
			if c.Take != nil {
				status = c.Take.Status
			}
			clips = append(clips, map[string]any{"n": c.N, "target": fmt.Sprintf("%d.%d", number, c.N), "title": c.Title, "seconds": c.Seconds, "status": status, "versions": len(c.TakeResources) + map[bool]int{true: 1, false: 0}[c.Take != nil && c.Take.Status == "succeeded"], "cost": c.Cost, "prompt_start": firstRunes(c.Prompt, 300)})
		}
		episodes = append(episodes, map[string]any{"episode": number, "settings": view.Episode.Settings, "clips": clips})
	}
	if len(episodes) > 0 {
		out["episodes"] = episodes
	}
	raw, _ := json.Marshal(out)
	return string(raw)
}

func firstRunes(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return string(runes[:n]) + "…"
}

func shortDramaChatSystem(user *model.User, item *model.ShortDramaProject, screen string) string {
	name := firstNonEmptyString(user.DisplayName, user.Username)
	return fmt.Sprintf(`You are the producer agent of OmniMuse Short Drama Studio, working on the user's series %q. The user (%s) talks to you in the side panel of the web page; they are on the %q screen.

Reply in the user's language, short and plain (one to three sentences). Never invent facts about the project: call get_project first when you need the current state.

What you can do:
- Free, do it at once: change a character's, location's or prop's written facts (update_entity), or edit a clip's prompt text (update_clip_prompt).
- Paid, never do it yourself: propose_action makes a card with the price that the user approves. Kinds: "faces" (4 new face options for a character), "edit_picture" (edit an existing picture with an instruction: field face, sheet or image; a changed face also redraws that character's sheet), "sheet" (redraw a character's sheet), "image" (redraw a location or prop), "clip" (generate or regenerate a clip at the current model and quality).
- Clips are named "E.N" (episode E, clip N, as get_project lists them in "target"); a bare number means episode 1.
- When the user's words start with an entity tag like <<<drama-object:ID>>>, the change is about that entity; <<<drama-object:clip:E.N>>> is clip N of episode E (to change it: update_clip_prompt with that episode and clip, then propose_action kind clip with target "E.N" to make it again).

After proposing, tell the user in one line what the card does and its price. Do not ask for approval in words; the card has the button.`, item.Title, name, firstNonEmptyString(screen, item.Phase))
}

func shortDramaChatTools() []map[string]interface{} {
	tool := func(name, description string, properties map[string]any, required []string) map[string]interface{} {
		parameters := map[string]any{"type": "object", "properties": properties}
		if len(required) > 0 {
			parameters["required"] = required
		}
		return map[string]interface{}{"type": "function", "function": map[string]any{"name": name, "description": description, "parameters": parameters}}
	}
	return []map[string]interface{}{
		tool("get_project", "The project's current state: cast with ids and statuses, clips with numbers, statuses and prices.", map[string]any{}, nil),
		tool("update_entity", "Change the written facts of a character, location or prop (free). Give the full new description.", map[string]any{
			"id":          map[string]any{"type": "string"},
			"description": map[string]any{"type": "string"},
		}, []string{"id", "description"}),
		tool("get_clip_prompt", "A clip's full prompt text and its length, before you change it (get_project shows only its first words).", map[string]any{
			"episode": map[string]any{"type": "integer", "description": "episode number, 1 when left out"},
			"clip":    map[string]any{"type": "integer"},
		}, []string{"clip"}),
		tool("update_clip_prompt", "Replace a clip's prompt text (free). Keep the prompt's fixed structure and every reference line; change only what the user asked. A video prompt is at most 11,500 characters (the voices added at generation need the rest).", map[string]any{
			"episode": map[string]any{"type": "integer", "description": "episode number, 1 when left out"},
			"clip":    map[string]any{"type": "integer"},
			"prompt":  map[string]any{"type": "string"},
		}, []string{"clip", "prompt"}),
		tool("propose_action", "Make a paid action card the user approves.", map[string]any{
			"kind":        map[string]any{"type": "string", "enum": []string{"faces", "edit_picture", "sheet", "image", "clip"}},
			"target":      map[string]any{"type": "string", "description": "entity id, or \"E.N\" (episode E, clip N) for kind clip"},
			"field":       map[string]any{"type": "string", "enum": []string{"face", "sheet", "image"}, "description": "for edit_picture"},
			"instruction": map[string]any{"type": "string", "description": "for edit_picture: what to change, in English"},
			"title":       map[string]any{"type": "string", "description": "short card title, e.g. Edit Nadia, face"},
		}, []string{"kind", "target", "title"}),
	}
}

func (s *Service) runShortDramaChat(user *model.User, projectID, screen string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	started := time.Now()
	defer func() {
		if r := recover(); r != nil {
			slog.Error("short drama chat panic", "project", projectID, "panic", r)
		}
		s.updateShortDramaChat(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) { state.Chat.Running = false })
	}()
	item, err := s.repo.ShortDramaProject(user.ID, projectID)
	if err != nil || item == nil {
		return
	}
	state := readShortDramaState(item)
	messages := []map[string]interface{}{}
	for _, message := range state.Chat.Messages {
		switch message.Role {
		case "user":
			text := message.Text
			if message.Entity != "" {
				text = "<<<drama-object:" + message.Entity + ">>> " + text
			}
			messages = append(messages, map[string]interface{}{"role": "user", "content": text})
		case "assistant":
			if strings.TrimSpace(message.Text) != "" {
				messages = append(messages, map[string]interface{}{"role": "assistant", "content": message.Text})
			}
		}
	}
	if len(messages) > 30 {
		messages = messages[len(messages)-30:]
	}
	for len(messages) > 0 && messages[0]["role"] != "user" {
		messages = messages[1:]
	}
	if len(messages) == 0 {
		return
	}
	channel, channelModel, err := s.shortDramaPreferredModel(shortDramaLightModel)
	if err != nil {
		channel, channelModel, err = s.shortDramaAgentModel()
	}
	if err != nil {
		return
	}
	config, err := s.resolveProviderConfig(providerConfig{ChannelID: channel.ID, ChannelModelKey: channelModel.ModelKey})
	if err != nil {
		return
	}
	reply := ShortDramaChatMessage{ID: newID(), Role: "assistant", CreatedAt: time.Now().UTC()}
	stream := true
	for round := 0; round < 10; round++ {
		callCtx, callCancel := context.WithTimeout(ctx, 3*time.Minute)
		callCtx = context.WithValue(callCtx, providerAnalyticsKey{}, providerAnalyticsContext{
			Service: s, Billing: s.taskBilling(), UserID: user.ID, ChannelID: channel.ID, Capability: "text",
			Operation: "short_drama_chat", Model: channelModel.ModelKey, ProxyURL: channel.ProxyURL,
		})
		callCtx = withProtocolRegistry(callCtx, s.protocolRegistry())
		tools := shortDramaChatTools()
		if round == 9 {
			tools = nil
		}
		canonical := &canonicalAgentRequest{Messages: messages, Tools: tools, ToolChoice: "auto", SystemPrompt: shortDramaChatSystem(user, item, screen), PromptCacheKey: "short-drama-chat", Effort: shortDramaEffort}
		result, err := runAgentToolTask(callCtx, canvasGenerationInput{Mode: "text", Config: config, Metadata: map[string]interface{}{}, AgentRequests: &agentToolRequests{Canonical: canonical}, TextOptions: canvasTextOptions{Stream: &stream, MaxOutputTokens: 12000}})
		callCancel()
		if err != nil {
			slog.Warn("short drama chat model call failed", "project", projectID, "round", round, "error", err)
			reply.Text = "AI 暂时出错，请再说一次。"
			break
		}
		text, _ := result["text"].(string)
		calls := helpAssistantCalls(result["toolCalls"])
		if len(calls) == 0 {
			reply.Text = strings.TrimSpace(text)
			break
		}
		assistant := map[string]interface{}{"role": "assistant", "content": text}
		toolCalls := make([]interface{}, 0, len(calls))
		for _, call := range calls {
			toolCalls = append(toolCalls, map[string]interface{}{"id": call.ID, "type": "function", "function": map[string]interface{}{"name": call.Function.Name, "arguments": call.Function.Arguments}})
		}
		assistant["tool_calls"] = toolCalls
		messages = append(messages, assistant)
		for _, call := range calls {
			output, step, action := s.runShortDramaChatTool(ctx, user, projectID, call.Function.Name, call.Function.Arguments)
			if step != "" {
				reply.Steps = append(reply.Steps, ShortDramaChatStep{Label: step})
			}
			if action != nil {
				reply.Action = action
			}
			messages = append(messages, map[string]interface{}{"role": "tool", "tool_call_id": call.ID, "content": output})
		}
	}
	reply.Seconds = int(time.Since(started).Seconds())
	autoApprove := false
	s.updateShortDramaChat(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		state.Chat.Messages = append(state.Chat.Messages, reply)
		autoApprove = state.Chat.AutoRun && reply.Action != nil
	})
	if autoApprove {
		_, _ = s.ShortDramaChatDecide(context.Background(), user, projectID, reply.Action.ID, true)
	}
}

func (s *Service) runShortDramaChatTool(ctx context.Context, user *model.User, projectID, name, arguments string) (string, string, *ShortDramaChatAction) {
	item, err := s.repo.ShortDramaProject(user.ID, projectID)
	if err != nil || item == nil {
		return "error: project not found", "", nil
	}
	switch name {
	case "get_project":
		return s.shortDramaChatSummary(item), "项目资料、进度", nil
	case "update_entity":
		var in struct {
			ID          string `json:"id"`
			Description string `json:"description"`
		}
		if json.Unmarshal([]byte(arguments), &in) != nil || strings.TrimSpace(in.ID) == "" {
			return "error: id and description are required", "", nil
		}
		found := false
		s.updateShortDramaChat(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			if state.Cast == nil {
				return
			}
			for i := range state.Cast.Entities {
				if state.Cast.Entities[i].ID == in.ID {
					state.Cast.Entities[i].Description = strings.TrimSpace(in.Description)
					found = true
				}
			}
		})
		if !found {
			return "error: no such entity", "", nil
		}
		return "saved", "修改资料", nil
	case "get_clip_prompt":
		var in struct {
			Episode int `json:"episode"`
			Clip    int `json:"clip"`
		}
		if json.Unmarshal([]byte(arguments), &in) != nil || in.Clip == 0 {
			return "error: clip is required", "", nil
		}
		item, err := s.repo.ShortDramaProject(user.ID, projectID)
		if err != nil || item == nil {
			return "error: project not found", "", nil
		}
		view := episodeView(readShortDramaState(item), max(in.Episode, 1))
		if view.Episode != nil {
			for _, clip := range view.Episode.Clips {
				if clip.N == in.Clip {
					return fmt.Sprintf("%d characters (at most %d):\n%s", len([]rune(clip.Prompt)), shortDramaClipPromptMax, clip.Prompt), "", nil
				}
			}
		}
		return "error: no such clip", "", nil
	case "update_clip_prompt":
		var in struct {
			Episode int    `json:"episode"`
			Clip    int    `json:"clip"`
			Prompt  string `json:"prompt"`
		}
		if json.Unmarshal([]byte(arguments), &in) != nil || in.Clip == 0 || strings.TrimSpace(in.Prompt) == "" {
			return "error: clip and prompt are required", "", nil
		}
		episode := max(in.Episode, 1)
		found := false
		s.updateShortDramaChat(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			view := episodeView(*state, episode)
			if view.Episode == nil {
				return
			}
			for i := range view.Episode.Clips {
				clip := &view.Episode.Clips[i]
				if clip.N == in.Clip {
					clip.Prompt = strings.TrimSpace(in.Prompt)
					if clip.Params != nil {
						clip.Params["prompt"] = clip.Prompt
					}
					found = true
				}
			}
			putEpisodeView(state, episode, view)
		})
		if !found {
			return "error: no such clip", "", nil
		}
		if n := len([]rune(strings.TrimSpace(in.Prompt))); n > shortDramaClipPromptMax {
			return fmt.Sprintf("saved, but it is %d characters, over the %d limit: shorten it and save again", n, shortDramaClipPromptMax), fmt.Sprintf("修改第 %d 集第 %d 段的 prompt", episode, in.Clip), nil
		}
		return "saved", fmt.Sprintf("修改第 %d 集第 %d 段的 prompt", episode, in.Clip), nil
	case "propose_action":
		var in struct {
			Kind        string `json:"kind"`
			Target      string `json:"target"`
			Field       string `json:"field"`
			Instruction string `json:"instruction"`
			Title       string `json:"title"`
		}
		if json.Unmarshal([]byte(arguments), &in) != nil || in.Kind == "" || in.Target == "" {
			return "error: kind and target are required", "", nil
		}
		action := &ShortDramaChatAction{ID: newID(), Kind: in.Kind, Target: in.Target, Field: in.Field, Title: firstNonEmptyString(in.Title, in.Kind), Detail: in.Instruction, Status: "pending", Payload: in.Instruction}
		action.Cost = s.shortDramaActionCost(ctx, user, item, action)
		return fmt.Sprintf("card made: %s, cost %.2f credits; the user approves it on the page", action.Title, action.Cost), "准备动作卡", action
	}
	return "error: unknown tool", "", nil
}

func (s *Service) shortDramaActionCost(ctx context.Context, user *model.User, item *model.ShortDramaProject, action *ShortDramaChatAction) float64 {
	estimate := func(kind string, params map[string]any) float64 {
		res, err := s.EstimateWorkflowCost(ctx, user, kind, params)
		if err != nil {
			return 0
		}
		credits, _ := res["credits"].(float64)
		return credits
	}
	picture := estimate("image", map[string]any{"model": shortDramaPictureModel, "aspect_ratio": "16:9", "resolution": "2k", "prompt": "x"})
	switch action.Kind {
	case "faces":
		return estimate("image", map[string]any{"model": shortDramaFaceModel, "aspect_ratio": "3:4", "prompt": "x"})
	case "edit_picture":
		if action.Field == "face" {
			return picture * 2
		}
		return picture
	case "sheet", "image":
		return picture
	case "clip":
		episode, n := shortDramaClipTarget(action.Target)
		view := episodeView(readShortDramaState(item), episode)
		if view.Episode != nil {
			for _, clip := range view.Episode.Clips {
				if clip.N == n {
					return clip.Cost * float64(view.Episode.Settings.normalized().Count)
				}
			}
		}
	}
	return 0
}

// ShortDramaChatDecide 批准或停止一张动作卡。
func (s *Service) ShortDramaChatDecide(ctx context.Context, user *model.User, id, actionID string, approve bool) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	var action *ShortDramaChatAction
	state := readShortDramaState(item)
	if state.Chat != nil {
		for i := range state.Chat.Messages {
			if a := state.Chat.Messages[i].Action; a != nil && a.ID == actionID {
				copied := *a
				action = &copied
			}
		}
	}
	if action == nil || action.Status != "pending" {
		return ShortDramaProjectView{}, BadAuthRequest("这张卡已经处理过了")
	}
	status, failure := "stopped", ""
	if approve {
		status = "done"
		if err := s.executeShortDramaAction(ctx, user, item.ID, action); err != nil {
			status, failure = "failed", err.Error()
		}
	}
	s.updateShortDramaChat(item.ID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		for i := range state.Chat.Messages {
			if a := state.Chat.Messages[i].Action; a != nil && a.ID == actionID {
				a.Status, a.Error = status, failure
			}
		}
		if approve && status == "done" {
			state.Chat.Messages = append(state.Chat.Messages, ShortDramaChatMessage{ID: newID(), Role: "note", Text: fmt.Sprintf("已开始：%s（约 %.2f 积分）。做好后会出现在页面上。", action.Title, action.Cost), CreatedAt: time.Now().UTC()})
		}
	})
	return s.ShortDramaProjectLive(ctx, user, item.ID)
}

func (s *Service) executeShortDramaAction(ctx context.Context, user *model.User, projectID string, action *ShortDramaChatAction) error {
	switch action.Kind {
	case "faces", "sheet", "image":
		_, err := s.ShortDramaCastAct(ctx, user, projectID, ShortDramaCastAction{Entity: action.Target, Action: action.Kind})
		return err
	case "clip":
		episode, n := shortDramaClipTarget(action.Target)
		if n == 0 {
			return fmt.Errorf("片段编号不对")
		}
		_, err := s.ShortDramaEpisodeAct(ctx, user, projectID, ShortDramaEpisodeAction{Episode: episode, Action: "regenerate", Clip: n})
		return err
	case "edit_picture":
		return s.editShortDramaPicture(ctx, user, projectID, action)
	}
	return fmt.Errorf("不认识的动作")
}

// editShortDramaPicture 用 Seedream 5.5 在原图上改；改了脸就用新脸重做设定图。
func (s *Service) editShortDramaPicture(ctx context.Context, user *model.User, projectID string, action *ShortDramaChatAction) error {
	item, err := s.repo.ShortDramaProject(user.ID, projectID)
	if err != nil || item == nil {
		return fmt.Errorf("项目不存在")
	}
	state := readShortDramaState(item)
	if state.Cast == nil {
		return fmt.Errorf("角色和场景还没准备好")
	}
	for i := range state.Cast.Entities {
		entity := &state.Cast.Entities[i]
		if entity.ID != action.Target {
			continue
		}
		var source string
		aspect := "16:9"
		switch action.Field {
		case "face":
			if entity.Face != nil {
				source = entity.Face.Media
			}
			aspect = "3:4"
		case "sheet":
			if entity.Sheet != nil && len(entity.Sheet.Resources) > 0 {
				source = entity.Sheet.Resources[0]
			}
		default:
			if entity.Image != nil && len(entity.Image.Resources) > 0 {
				source = entity.Image.Resources[0]
			}
		}
		if source == "" {
			return fmt.Errorf("还没有可以改的图")
		}
		prompt := "Edit the attached reference image: " + strings.TrimSpace(action.Payload) + ". Everything else stays exactly as in the attached reference image: the same framing, light, background and style."
		gen := s.submitShortDramaGen(ctx, user, map[string]any{"model": shortDramaPictureModel, "prompt": prompt, "aspect_ratio": aspect, "resolution": "2k", "medias": []any{map[string]any{"role": "image_references", "value": source}}})
		if gen.Job == "" {
			return fmt.Errorf("%s", firstNonEmptyString(gen.Error, "送出失败"))
		}
		switch action.Field {
		case "face":
			gen.HistoryResources = append(append([]string{}, entity.Face.HistoryResources...), entity.Face.Resources...)
			gen.PendingPick = true
			entity.Face = gen
			entity.Sheet = nil
		case "sheet":
			if entity.Sheet != nil {
				gen.HistoryResources = append(append([]string{}, entity.Sheet.HistoryResources...), entity.Sheet.Resources...)
			}
			entity.Sheet = gen
		default:
			if entity.Image != nil {
				gen.HistoryResources = append(append([]string{}, entity.Image.HistoryResources...), entity.Image.Resources...)
			}
			entity.Image = gen
		}
		return s.saveShortDramaState(item, state)
	}
	return fmt.Errorf("找不到这个角色或场景")
}

// shortDramaClipTarget 读「E.N」（第 E 集第 N 段）或「N」（第 1 集），也接受 clip:E.N。
func shortDramaClipTarget(target string) (int, int) {
	target = strings.TrimPrefix(strings.TrimSpace(target), "clip:")
	var episode, n int
	if _, err := fmt.Sscanf(target, "%d.%d", &episode, &n); err == nil && episode > 0 && n > 0 {
		return episode, n
	}
	if _, err := fmt.Sscanf(target, "%d", &n); err == nil && n > 0 {
		return 1, n
	}
	return 1, 0
}

// shortDramaClipPromptMax 是一段影片 prompt 的上限：Seedance 2.5 后台设 12,000 字（官方没有硬上限），生成时还会加上「用第几段声音」的标记。
const shortDramaClipPromptMax = 11500
