package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// MCP 的 /short-drama 跑在用户的沙盒里（~/short-drama/<slug>/plan.json）。角色声音和 admin 选的影片模型存在同一个文件夹的
// omnimuse.json；片段参数（check.py 写的 args/*.json）照原样送来，服务器送出前才附声音、换模型，不改沙盒里的文件。

const shortDramaRunSettingsFile = "omnimuse.json"

// shortDramaMCPVideoModels 是 MCP 短剧能选的影片模型：官方 Seedance 2.5，或只给 admin 的 Seedance 2.5 - B。
var shortDramaMCPVideoModels = map[string]bool{"seedance_2_5": false, "Seedance 2.5 - B": true}

type ShortDramaRunVoice struct {
	Status  string  `json:"status"` // designing / ready / failed
	Task    string  `json:"task,omitempty"`
	MediaID string  `json:"media_id,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	Note    string  `json:"note,omitempty"`
	Source  string  `json:"source,omitempty"` // designed / uploaded
	Error   string  `json:"error,omitempty"`
}

type ShortDramaRunSettings struct {
	VideoModel string                         `json:"video_model,omitempty"`
	Voices     map[string]*ShortDramaRunVoice `json:"voices,omitempty"`
}

type ShortDramaSetupInput struct {
	Folder     string
	Action     string // voices / voice_upload / video_model / status
	MediaID    string // voice_upload: the user's own recording (media_upload id or a finished job id)
	Character  string
	Note       string
	VideoModel string
}

type ShortDramaSetupVoice struct {
	Character string  `json:"character"`
	Name      string  `json:"name,omitempty"`
	Status    string  `json:"status"`
	MediaID   string  `json:"media_id,omitempty"`
	Seconds   float64 `json:"seconds,omitempty"`
	Source    string  `json:"source,omitempty"`
	ListenURL string  `json:"listen_url,omitempty"`
	Error     string  `json:"error,omitempty"`
}

type ShortDramaSetupResult struct {
	Folder     string                 `json:"folder"`
	VideoModel string                 `json:"video_model"`
	Voices     []ShortDramaSetupVoice `json:"voices"`
	NoVoice    map[string]string      `json:"no_voice,omitempty"`
	Pending    bool                   `json:"pending,omitempty"`
}

type shortDramaRunPlan struct {
	Setting    any              `json:"setting"`
	Characters []map[string]any `json:"characters"`
	Scenes     []struct {
		Lines []struct {
			Who  any    `json:"who"`
			Kind string `json:"kind"`
			Text string `json:"text"`
		} `json:"lines"`
	} `json:"scenes"`
	Clips []struct {
		N     int `json:"n"`
		Audio []struct {
			Who any `json:"who"`
		} `json:"audio"`
	} `json:"clips"`
}

func (p *shortDramaRunPlan) character(id string) map[string]any {
	for _, c := range p.Characters {
		if planString(c["id"]) == id {
			return c
		}
	}
	return nil
}

func (p *shortDramaRunPlan) cards() map[string]string {
	out := map[string]string{}
	for _, c := range p.Characters {
		out[planString(c["id"])] = planString(c["voice"])
	}
	return out
}

func (p *shortDramaRunPlan) speakers(n int) []string {
	out := []string{}
	for _, clip := range p.Clips {
		if clip.N != n {
			continue
		}
		for _, line := range clip.Audio {
			if who := fmt.Sprint(line.Who); who != "" && who != "<nil>" && !containsString(out, who) {
				out = append(out, who)
			}
		}
	}
	return out
}

// needsVoice 跟网站一样：在两段以上片段说话的成年人和青少年才锁声音；12 岁以下 ElevenLabs 不做，靠声音卡。
func (p *shortDramaRunPlan) needsVoice() ([]string, map[string]string) {
	clips := map[string]map[int]bool{}
	for _, clip := range p.Clips {
		for _, line := range clip.Audio {
			who := fmt.Sprint(line.Who)
			if clips[who] == nil {
				clips[who] = map[int]bool{}
			}
			clips[who][clip.N] = true
		}
	}
	need, skip := []string{}, map[string]string{}
	for _, c := range p.Characters {
		id := planString(c["id"])
		switch {
		case len(clips[id]) == 0:
			continue
		case planString(c["voice"]) == "":
			skip[id] = "no voice card"
		case shortDramaVoiceBand(planString(c["age"])) == 0:
			skip[id] = "a child: the video model voices them from the voice card"
		case len(clips[id]) < 2:
			skip[id] = "speaks in one clip only: the voice card is enough"
		default:
			need = append(need, id)
		}
	}
	return need, skip
}

func (p *shortDramaRunPlan) speaks(id string) bool {
	for _, clip := range p.Clips {
		for _, line := range clip.Audio {
			if fmt.Sprint(line.Who) == id {
				return true
			}
		}
	}
	return len(p.lines(id)) > 0
}

func (p *shortDramaRunPlan) lines(id string) []string {
	out := []string{}
	for _, scene := range p.Scenes {
		for _, line := range scene.Lines {
			if fmt.Sprint(line.Who) == id && line.Kind != "action" && strings.TrimSpace(line.Text) != "" {
				out = append(out, strings.TrimSpace(line.Text))
			}
		}
	}
	return out
}

// shortDramaRunFolder 只接受 ~/short-drama/<slug>，回传 /home/user/short-drama/<slug>。
func shortDramaRunFolder(folder string) (string, error) {
	folder = strings.TrimSpace(folder)
	if strings.HasPrefix(folder, "~/") {
		folder = "/home/user/" + strings.TrimPrefix(folder, "~/")
	}
	folder = path.Clean(folder)
	if path.Dir(folder) != "/home/user/short-drama" || path.Base(folder) == "" {
		return "", fmt.Errorf("folder 要是 ~/short-drama/<slug>：%s", folder)
	}
	return folder, nil
}

func (s *Service) readShortDramaRun(ctx context.Context, user *model.User, folder string) (*shortDramaRunPlan, *ShortDramaRunSettings, error) {
	data, err := s.ReadSandboxFile(ctx, user, folder+"/plan.json", 8<<20)
	if err != nil {
		return nil, nil, fmt.Errorf("读不到 %s/plan.json：%w", folder, err)
	}
	var plan shortDramaRunPlan
	if err := json.Unmarshal(data, &plan); err != nil {
		return nil, nil, fmt.Errorf("plan.json 不是 JSON：%w", err)
	}
	settings := &ShortDramaRunSettings{}
	if raw, err := s.ReadSandboxFile(ctx, user, folder+"/"+shortDramaRunSettingsFile, 1<<20); err == nil {
		_ = json.Unmarshal(raw, settings)
	}
	if settings.Voices == nil {
		settings.Voices = map[string]*ShortDramaRunVoice{}
	}
	return &plan, settings, nil
}

func (s *Service) writeShortDramaRunSettings(ctx context.Context, user *model.User, folder string, settings *ShortDramaRunSettings) error {
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	file := folder + "/" + shortDramaRunSettingsFile
	command := fmt.Sprintf("printf %%s %s | base64 -d > %s.tmp && mv %s.tmp %s", base64.StdEncoding.EncodeToString(data), shellQuote(file), shellQuote(file), shellQuote(file))
	out, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: command, TimeoutSeconds: 30})
	if err != nil {
		return err
	}
	if out.ExitCode == nil || *out.ExitCode != 0 {
		return fmt.Errorf("写不进 %s：%s", file, firstRunes(out.Stderr, 200))
	}
	return nil
}

// ShortDramaSetup 是 MCP 的 short_drama_setup：设计角色声音（免费，ElevenLabs 经腾讯云）、选影片模型、看状态。
func (s *Service) ShortDramaSetup(ctx context.Context, user *model.User, input ShortDramaSetupInput) (*ShortDramaSetupResult, error) {
	folder, err := shortDramaRunFolder(input.Folder)
	if err != nil {
		return nil, err
	}
	plan, settings, err := s.readShortDramaRun(ctx, user, folder)
	if err != nil {
		return nil, err
	}
	need, skip := plan.needsVoice()
	switch input.Action {
	case "video_model":
		name := strings.TrimSpace(input.VideoModel)
		adminOnly, ok := shortDramaMCPVideoModels[name]
		if !ok {
			return nil, errors.New(`video_model 只能是 "seedance_2_5" 或 "Seedance 2.5 - B"`)
		}
		if adminOnly && user.Role != model.UserRoleAdmin {
			return nil, errors.New("Seedance 2.5 - B 只给 admin 用")
		}
		settings.VideoModel = name
		if name == "seedance_2_5" {
			settings.VideoModel = ""
		}
		if err := s.writeShortDramaRunSettings(ctx, user, folder, settings); err != nil {
			return nil, err
		}
	case "voices":
		if _, _, err := s.shortDramaMPSKeys(); err != nil {
			return nil, errors.New("角色声音现在做不了（ElevenLabs 没有设定好）：片段照声音卡文字配音")
		}
		targets := []string{}
		if id := strings.TrimSpace(input.Character); id != "" {
			if !containsString(need, id) {
				why := skip[id]
				if why == "" {
					why = "not a speaking character of plan.json"
				}
				return nil, fmt.Errorf("%s 不做声音：%s", id, why)
			}
			targets = []string{id}
		} else {
			for _, id := range need {
				if v := settings.Voices[id]; v == nil || (v.Status == "failed" && v.Source != "uploaded") {
					targets = append(targets, id)
				}
			}
		}
		for _, id := range targets {
			note := strings.TrimSpace(input.Note)
			if note == "" && settings.Voices[id] != nil && input.Character == "" {
				note = settings.Voices[id].Note
			}
			settings.Voices[id] = s.startShortDramaRunVoice(ctx, plan, id, note)
		}
		if len(targets) > 0 {
			if err := s.writeShortDramaRunSettings(ctx, user, folder, settings); err != nil {
				return nil, err
			}
		}
		s.waitShortDramaRunVoices(ctx, user, folder, settings, 100*time.Second)
	case "voice_upload":
		id := strings.TrimSpace(input.Character)
		if plan.character(id) == nil || !plan.speaks(id) {
			return nil, fmt.Errorf("%s 不是 plan.json 里说话的角色", id)
		}
		if strings.TrimSpace(input.MediaID) == "" {
			return nil, errors.New("voice_upload 要给 media_id：用户上传的录音")
		}
		resourceID, kind, err := s.workflowMediaResource(ctx, user, strings.TrimSpace(input.MediaID))
		if err != nil {
			return nil, err
		}
		if kind != "audio" && kind != "video" {
			return nil, fmt.Errorf("%s 不是录音（%s）", input.MediaID, kind)
		}
		url := s.shortDramaResourceURL(user.ID, resourceID)
		if url == "" {
			return nil, errors.New("找不到这段录音的网址")
		}
		sample, seconds, err := s.shortDramaCutVoiceSample(ctx, user, url)
		if err != nil {
			return nil, err
		}
		settings.Voices[id] = &ShortDramaRunVoice{Status: "ready", MediaID: sample, Seconds: seconds, Source: "uploaded"}
		if err := s.writeShortDramaRunSettings(ctx, user, folder, settings); err != nil {
			return nil, err
		}
	case "status", "":
	default:
		return nil, errors.New(`action 只能是 "voices"、"voice_upload"、"video_model" 或 "status"`)
	}
	return s.shortDramaSetupResult(user, folder, plan, settings, need, skip), nil
}

func (s *Service) startShortDramaRunVoice(ctx context.Context, plan *shortDramaRunPlan, id, note string) *ShortDramaRunVoice {
	c := plan.character(id)
	card := planString(c["voice"])
	if note != "" {
		card = strings.TrimSuffix(strings.TrimSpace(card), ".") + "; " + note
	}
	sex := ""
	if profile, ok := c["profile"].(map[string]any); ok {
		sex = strings.ToLower(planString(profile["sex"]))
	}
	setting, _ := plan.Setting.(string)
	prompt, preview := shortDramaVoiceDesign(planString(c["age"]), sex, card, shortDramaVoiceLanguage(plan.lines(id)), setting)
	res, err := s.shortDramaMPS(ctx, "DesignVoiceAsync", map[string]any{
		"Prompt":       prompt,
		"Text":         preview,
		"VoiceProfile": map[string]any{"Name": fmt.Sprintf("sd-mcp-%s-%d", firstRunes(id, 16), time.Now().UnixNano()%1000000)},
		"ExtParam":     `{"engine":"tts-l1"}`,
	})
	if err != nil {
		return &ShortDramaRunVoice{Status: "failed", Note: note, Error: err.Error()}
	}
	return &ShortDramaRunVoice{Status: "designing", Task: planString(res["TaskId"]), Note: note, Source: "designed"}
}

// waitShortDramaRunVoices 等设计中的声音做好（最多 limit），剪成约 7 秒的参考音频，存进用户的素材，写回 omnimuse.json。
func (s *Service) waitShortDramaRunVoices(ctx context.Context, user *model.User, folder string, settings *ShortDramaRunSettings, limit time.Duration) {
	deadline := time.Now().Add(limit)
	for {
		pending, changed := false, false
		for _, voice := range settings.Voices {
			if voice.Status != "designing" || voice.Task == "" {
				continue
			}
			res, err := s.shortDramaMPS(ctx, "DescribeDesignTask", map[string]any{"TaskId": voice.Task})
			status := ""
			if res != nil {
				status = planString(res["Status"])
			}
			switch {
			case status == "success" && planString(res["AudioUrl"]) != "":
				sample, seconds, err := s.shortDramaCutVoiceSample(ctx, user, planString(res["AudioUrl"]))
				s.deleteElevenLabsVoice(ctx, planString(res["VoiceId"]))
				if err != nil {
					voice.Status, voice.Error = "failed", err.Error()
				} else {
					voice.Status, voice.MediaID, voice.Seconds, voice.Error = "ready", sample, seconds, ""
				}
				changed = true
			case status == "fail" || (err != nil && status != "processing"):
				voice.Status, voice.Error = "failed", "设计失败"
				if err != nil {
					voice.Error = err.Error()
				}
				changed = true
			default:
				pending = true
			}
		}
		if changed {
			_ = s.writeShortDramaRunSettings(ctx, user, folder, settings)
		}
		if !pending || time.Now().After(deadline) || ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (s *Service) shortDramaSetupResult(user *model.User, folder string, plan *shortDramaRunPlan, settings *ShortDramaRunSettings, need []string, skip map[string]string) *ShortDramaSetupResult {
	out := &ShortDramaSetupResult{Folder: folder, VideoModel: firstNonEmpty(settings.VideoModel, "seedance_2_5"), Voices: []ShortDramaSetupVoice{}}
	if len(skip) > 0 {
		out.NoVoice = skip
	}
	ids := append([]string{}, need...)
	for id := range settings.Voices {
		if !containsString(ids, id) {
			ids = append(ids, id)
		}
	}
	sort.SliceStable(ids, func(i, j int) bool { return runVoiceOrder(need, ids[i]) < runVoiceOrder(need, ids[j]) })
	for _, id := range ids {
		item := ShortDramaSetupVoice{Character: id, Name: planString(plan.character(id)["name"]), Status: "not made"}
		if v := settings.Voices[id]; v != nil {
			item.Status, item.MediaID, item.Seconds, item.Error, item.Source = v.Status, v.MediaID, v.Seconds, v.Error, v.Source
			if v.MediaID != "" {
				item.ListenURL = s.shortDramaResourceURL(user.ID, v.MediaID)
			}
			if v.Status == "designing" {
				out.Pending = true
			}
		}
		out.Voices = append(out.Voices, item)
	}
	return out
}

func runVoiceOrder(values []string, target string) int {
	for i, value := range values {
		if value == target {
			return i
		}
	}
	return len(values)
}

var (
	shortDramaRunArgsRef  = regexp.MustCompile(`^sandbox:((?:~|/home/user)/short-drama/[^/#]+)/args/([A-Za-z0-9_.-]+)\.json#/requests$`)
	shortDramaRunClipSlot = regexp.MustCompile(`^clips\.(\d+)\.`)
)

// ApplyShortDramaRun 在送出 /short-drama 的片段（requests 来自 ~/short-drama/<slug>/args/*.json）之前：
// 有 omnimuse.json 就换成选好的影片模型，并把做好的角色声音附成参考音频。没有就原样送出。
func (s *Service) ApplyShortDramaRun(ctx context.Context, user *model.User, raw json.RawMessage, items []WorkflowBatchItem) ([]WorkflowBatchItem, []string, error) {
	var ref struct {
		Ref string `json:"ref"`
	}
	if json.Unmarshal(raw, &ref) != nil {
		return items, nil, nil
	}
	m := shortDramaRunArgsRef.FindStringSubmatch(strings.TrimSpace(ref.Ref))
	if m == nil {
		return items, nil, nil
	}
	folder, err := shortDramaRunFolder(m[1])
	if err != nil {
		return items, nil, nil
	}
	raw2, err := s.ReadSandboxFile(ctx, user, folder+"/"+shortDramaRunSettingsFile, 1<<20)
	if err != nil {
		return items, nil, nil
	}
	settings := &ShortDramaRunSettings{}
	if err := json.Unmarshal(raw2, settings); err != nil {
		return nil, nil, fmt.Errorf("%s 不是 JSON：%w", shortDramaRunSettingsFile, err)
	}
	if adminOnly := shortDramaMCPVideoModels[settings.VideoModel]; adminOnly && user.Role != model.UserRoleAdmin {
		return nil, nil, errors.New("Seedance 2.5 - B 只给 admin 用：用 short_drama_setup 把 video_model 改回 seedance_2_5")
	}
	plan, _, err := s.readShortDramaRun(ctx, user, folder)
	if err != nil {
		return nil, nil, err
	}
	var slots []string
	if data, err := s.ReadSandboxFile(ctx, user, folder+"/args/"+m[2]+".slots.json", 1<<20); err == nil {
		_ = json.Unmarshal(data, &slots)
	}
	cards := plan.cards()
	notes := []string{}
	out := make([]WorkflowBatchItem, len(items))
	for i, item := range items {
		params := item.Params
		label := fmt.Sprintf("request %d", i+1)
		if settings.VideoModel != "" && strings.EqualFold(planString(params["model"]), "seedance_2_5") {
			params = withParam(params, "model", settings.VideoModel)
			notes = append(notes, label+": model "+settings.VideoModel)
		}
		if i < len(slots) {
			if sm := shortDramaRunClipSlot.FindStringSubmatch(slots[i]); sm != nil {
				n, _ := strconv.Atoi(sm[1])
				label = fmt.Sprintf("request %d (clip %d)", i+1, n)
				next, attached := attachShortDramaVoices(params, plan.speakers(n), cards, func(who string) (string, float64, bool) {
					v := settings.Voices[who]
					if v == nil || v.Status != "ready" || v.MediaID == "" {
						return "", 0, false
					}
					return v.MediaID, v.Seconds, true
				})
				params = next
				for k, who := range attached {
					notes = append(notes, fmt.Sprintf("%s: %s's voice attached as audio %d", label, who, k+1+countAudio(item.Params)))
				}
			}
		}
		out[i] = WorkflowBatchItem{Index: item.Index, Params: params}
	}
	return out, notes, nil
}

func withParam(params map[string]any, key string, value any) map[string]any {
	out := map[string]any{}
	for k, v := range params {
		out[k] = v
	}
	out[key] = value
	return out
}

func countAudio(params map[string]any) int {
	medias, _ := params["medias"].([]any)
	n := 0
	for _, raw := range medias {
		if media, ok := raw.(map[string]any); ok && strings.Contains(planString(media["role"]), "audio") {
			n++
		}
	}
	return n
}
