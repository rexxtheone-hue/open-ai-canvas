package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/protocol"
)

// 角色声音（超出 Higgs：它只靠文字的声音卡）：用 ElevenLabs（腾讯云 MPS）照声音卡设计声音，用户挑一个，
// 再念一段 5–7 秒的台词当参考音频；生成片段时把说话的人的声音附上，提示词里写明用第几段音频。

const (
	shortDramaVoiceCandidates = 1
	shortDramaMPSHost         = "https://mps.intl.tencentcloudapi.com"
	shortDramaMPSRegion       = "ap-singapore"
	shortDramaVoiceProtocol   = "tencent-vod-elevenlabs" // 同一组腾讯云密钥（渠道「腾讯云 ElevenLabs」）
)

type ShortDramaVoiceCandidate struct {
	Task       string `json:"task,omitempty"`
	Status     string `json:"status"` // designing / ready / failed
	VoiceID    string `json:"voiceId,omitempty"`
	Preview    string `json:"preview,omitempty"`    // 试听的素材 ID
	PreviewURL string `json:"previewUrl,omitempty"` // 显示用，读项目时重新签名
	Error      string `json:"error,omitempty"`
}

type ShortDramaVoice struct {
	Candidates    []ShortDramaVoiceCandidate `json:"candidates,omitempty"`
	Picked        string                     `json:"picked,omitempty"` // 挑中的 VoiceID
	SampleStatus  string                     `json:"sampleStatus,omitempty"`
	Sample        string                     `json:"sample,omitempty"` // 参考音频的素材 ID
	SampleURL     string                     `json:"sampleUrl,omitempty"`
	SampleSeconds float64                    `json:"sampleSeconds,omitempty"`
	Error         string                     `json:"error,omitempty"`
}

// shortDramaMPSKeys 是「腾讯云 ElevenLabs」渠道的腾讯云密钥。
func (s *Service) shortDramaMPSKeys() (string, string, error) {
	channels, err := s.repo.SystemChannels(false)
	if err != nil {
		return "", "", err
	}
	for i := range channels {
		channel := &channels[i]
		if !channel.Enabled || channel.APIKey == "" || channel.SecretKey == "" {
			continue
		}
		models, err := s.repo.ChannelModels(channel.ID, false)
		if err != nil {
			continue
		}
		for _, m := range models {
			if m.Protocol == shortDramaVoiceProtocol {
				full, err := s.SystemChannel(channel.ID)
				if err != nil {
					return "", "", err
				}
				return strings.TrimSpace(full.APIKey), strings.TrimSpace(full.SecretKey), nil
			}
		}
	}
	return "", "", errors.New("还没有设定 ElevenLabs 渠道")
}

// shortDramaMPS 调用腾讯云 MPS（TC3 签名），回传 Response 里面的内容。
func (s *Service) shortDramaMPS(ctx context.Context, action string, body map[string]any) (map[string]any, error) {
	secretID, secretKey, err := s.shortDramaMPSKeys()
	if err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, shortDramaMPSHost+"/", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Version", "2019-06-12")
	if err := signProtocolTC3(req, secretID, secretKey, protocol.ManifestAuth{Service: "mps", Region: shortDramaMPSRegion}); err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var out struct {
		Response map[string]any `json:"Response"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Response == nil {
		return nil, fmt.Errorf("MPS 回应读不懂（HTTP %d）", resp.StatusCode)
	}
	if e, ok := out.Response["Error"].(map[string]any); ok {
		return nil, fmt.Errorf("%v：%v", e["Code"], e["Message"])
	}
	if code, ok := out.Response["ErrorCode"].(float64); ok && code != 0 && code != 100 {
		return out.Response, fmt.Errorf("%v", out.Response["Msg"])
	}
	return out.Response, nil
}

// shortDramaCharacterVoiceInfo 从各集的 plan 找这个角色的声音卡和台词。
func shortDramaCharacterVoiceInfo(state ShortDramaState, id string) (string, []string) {
	card := ""
	lines := []string{}
	for _, n := range shortDramaEpisodeNumbers(state) {
		var plan struct {
			Characters []map[string]any `json:"characters"`
			Scenes     []struct {
				Lines []struct {
					Who  any    `json:"who"`
					Kind string `json:"kind"`
					Text string `json:"text"`
				} `json:"lines"`
			} `json:"scenes"`
		}
		if json.Unmarshal(episodeView(state, n).Plan, &plan) != nil {
			continue
		}
		for _, c := range plan.Characters {
			if planString(c["id"]) == id && card == "" {
				card = planString(c["voice"])
			}
		}
		for _, scene := range plan.Scenes {
			for _, line := range scene.Lines {
				if fmt.Sprint(line.Who) == id && line.Kind != "action" && strings.TrimSpace(line.Text) != "" {
					lines = append(lines, strings.TrimSpace(line.Text))
				}
			}
		}
	}
	return card, lines
}

// shortDramaVoiceText 拼出至少 minChars 个字、最多 maxChars 个字的台词（设计试听至少要 100 个字）。
func shortDramaVoiceText(lines []string, minChars, maxChars int) string {
	if len(lines) == 0 {
		return ""
	}
	text := ""
	for i := 0; len([]rune(text)) < minChars && i < len(lines)*4; i++ {
		next := strings.TrimSpace(text + " " + lines[i%len(lines)])
		if len([]rune(next)) > maxChars && text != "" {
			break
		}
		text = next
	}
	return text
}

// shortDramaVoiceBand 声音只在青春期变：12 岁以下是小孩的声音，13 到 17 岁在变声，18 岁以上成年后就不再变（老了只是沙哑一点）。
// 回传 0 小孩、1 青少年、2 成年；读不到年龄回 -1。
func shortDramaVoiceBand(age string) int {
	years := shortDramaAgeYears(age)
	switch {
	case years <= 0:
		return -1
	case years <= 12:
		return 0
	case years <= 17:
		return 1
	}
	return 2
}

// shortDramaVoiceOwner 同一个人往上一个年龄找，同一个声音阶段的就共用那张卡的声音（阿杰 18 岁用 38 岁的，Pak Hamid 75 岁用六十多岁的）。
func shortDramaVoiceOwner(entities []ShortDramaCastEntity, entity *ShortDramaCastEntity) *ShortDramaCastEntity {
	owner := entity
	band := shortDramaVoiceBand(entity.Age)
	if band < 0 {
		return owner
	}
	for steps := 0; owner.AgeOf != "" && steps < 10; steps++ {
		prev := shortDramaEntityAt(entities, "character", owner.AgeOf)
		if prev == nil || shortDramaVoiceBand(prev.Age) != band {
			break
		}
		owner = prev
	}
	return owner
}

// shortDramaSpeakingClips 从各集计划的片段大纲（covers 指到的台词）算出每个角色在哪几段片段说话（「集.段」）。
// 还没有片段大纲时回传 nil。
func shortDramaSpeakingClips(state ShortDramaState) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	haveClips := false
	for _, n := range shortDramaEpisodeNumbers(state) {
		var plan struct {
			Scenes []struct {
				ID    string `json:"id"`
				Lines []struct {
					N    int    `json:"n"`
					Who  any    `json:"who"`
					Kind string `json:"kind"`
				} `json:"lines"`
			} `json:"scenes"`
			Clips []struct {
				N      int `json:"n"`
				Covers []struct {
					Scene string `json:"scene"`
					Line  int    `json:"line"`
				} `json:"covers"`
			} `json:"clips"`
		}
		if json.Unmarshal(episodeView(state, n).Plan, &plan) != nil {
			continue
		}
		speaker := map[string]string{}
		for _, scene := range plan.Scenes {
			for _, line := range scene.Lines {
				if who := fmt.Sprint(line.Who); line.Kind != "action" && who != "" && who != "<nil>" {
					speaker[fmt.Sprintf("%s/%d", scene.ID, line.N)] = who
				}
			}
		}
		for _, clip := range plan.Clips {
			haveClips = true
			for _, cover := range clip.Covers {
				who := speaker[fmt.Sprintf("%s/%d", cover.Scene, cover.Line)]
				if who == "" {
					continue
				}
				if out[who] == nil {
					out[who] = map[string]bool{}
				}
				out[who][fmt.Sprintf("%d.%d", n, clip.N)] = true
			}
		}
	}
	if !haveClips {
		return nil
	}
	return out
}

// shortDramaNeedsVoice 锁声音是为了跨片段一致：这个声音（连同共用它的其他年龄）只在一段片段里说话，就不用设计，靠声音卡文字。
func shortDramaNeedsVoice(entities []ShortDramaCastEntity, entity *ShortDramaCastEntity, clips map[string]map[string]bool) bool {
	if clips == nil {
		return true
	}
	owner := shortDramaVoiceOwner(entities, entity)
	seen := map[string]bool{}
	for i := range entities {
		other := &entities[i]
		if other.Kind != "character" || shortDramaVoiceOwner(entities, other) != owner {
			continue
		}
		for clip := range clips[other.ID] {
			seen[clip] = true
		}
	}
	return len(seen) >= 2
}

// StartShortDramaVoices 为一个角色设计一个声音（背景进行，做好后存成可以试听的素材）。
func (s *Service) StartShortDramaVoices(ctx context.Context, user *model.User, item *model.ShortDramaProject, entityID string) error {
	state := readShortDramaState(item)
	if state.Cast != nil {
		if entity := shortDramaEntityAt(state.Cast.Entities, "character", entityID); entity != nil {
			if owner := shortDramaVoiceOwner(state.Cast.Entities, entity); owner != entity {
				return BadAuthRequest("这个年龄和「" + owner.Name + "」共用同一个声音，请在那张卡片设计")
			}
			if !shortDramaNeedsVoice(state.Cast.Entities, entity, shortDramaSpeakingClips(state)) {
				return BadAuthRequest("这个角色只在一段片段里说话，不用设计声音")
			}
		}
	}
	card, lines := shortDramaCharacterVoiceInfo(state, entityID)
	if card == "" {
		return BadAuthRequest("这个角色没有声音卡")
	}
	preview := shortDramaVoiceText(lines, 110, 400)
	if preview == "" {
		return BadAuthRequest("这个角色没有台词，用不到声音")
	}
	if _, _, err := s.shortDramaMPSKeys(); err != nil {
		return err
	}
	prompt := card + ". A natural, native speaker of the language of these lines, with the accent of their setting: " + firstRunes(lines[0], 120)
	candidates := make([]ShortDramaVoiceCandidate, 0, shortDramaVoiceCandidates)
	for i := 0; i < shortDramaVoiceCandidates; i++ {
		res, err := s.shortDramaMPS(ctx, "DesignVoiceAsync", map[string]any{
			"Prompt":       prompt,
			"Text":         preview,
			"VoiceProfile": map[string]any{"Name": fmt.Sprintf("sd-%s-%s-%d", firstRunes(item.ID, 8), entityID, time.Now().UnixNano()%100000+int64(i))},
			"ExtParam":     `{"engine":"tts-l1"}`,
		})
		candidate := ShortDramaVoiceCandidate{Status: "designing"}
		if err != nil {
			candidate = ShortDramaVoiceCandidate{Status: "failed", Error: err.Error()}
		} else {
			candidate.Task = planString(res["TaskId"])
		}
		candidates = append(candidates, candidate)
	}
	s.updateShortDramaCast(item.ID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		for i := range state.Cast.Entities {
			if state.Cast.Entities[i].ID == entityID && state.Cast.Entities[i].Kind == "character" {
				voice := state.Cast.Entities[i].Voice
				if voice == nil {
					voice = &ShortDramaVoice{}
				}
				voice.Candidates, voice.Error = candidates, ""
				state.Cast.Entities[i].Voice = voice
			}
		}
	})
	go s.waitShortDramaVoices(*user, item.ID, entityID)
	return nil
}

func (s *Service) waitShortDramaVoices(user model.User, projectID, entityID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	for ctx.Err() == nil {
		time.Sleep(6 * time.Second)
		item, err := s.repo.ShortDramaProject(user.ID, projectID)
		if err != nil || item == nil {
			return
		}
		state := readShortDramaState(item)
		var voice *ShortDramaVoice
		for _, entity := range state.Cast.Entities {
			if entity.ID == entityID && entity.Kind == "character" {
				voice = entity.Voice
			}
		}
		if voice == nil {
			return
		}
		pending := false
		updates := map[int]ShortDramaVoiceCandidate{}
		for i, candidate := range voice.Candidates {
			if candidate.Status != "designing" || candidate.Task == "" {
				continue
			}
			res, err := s.shortDramaMPS(ctx, "DescribeDesignTask", map[string]any{"TaskId": candidate.Task})
			status := ""
			if res != nil {
				status = planString(res["Status"])
			}
			switch {
			case status == "success" && planString(res["VoiceId"]) != "":
				next := candidate
				next.Status, next.VoiceID = "ready", planString(res["VoiceId"])
				if url := planString(res["AudioUrl"]); url != "" {
					if resource, err := s.ImportResourceURL(user.ID, url, "", 0, 0, 0); err == nil {
						next.Preview = resource.ID
					}
				}
				updates[i] = next
			case status == "fail" || (err != nil && status != "processing"):
				message := "设计失败"
				if err != nil {
					message = err.Error()
				}
				updates[i] = ShortDramaVoiceCandidate{Task: candidate.Task, Status: "failed", Error: message}
			default:
				pending = true
			}
		}
		if len(updates) > 0 {
			s.updateShortDramaCast(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
				for e := range state.Cast.Entities {
					entity := &state.Cast.Entities[e]
					if entity.ID != entityID || entity.Voice == nil {
						continue
					}
					for i, next := range updates {
						if i < len(entity.Voice.Candidates) && entity.Voice.Candidates[i].Task == next.Task {
							entity.Voice.Candidates[i] = next
						}
					}
				}
			})
		}
		if !pending {
			return
		}
	}
}

// PickShortDramaVoice 选定一个声音，用它念一段 5–7 秒的台词当参考音频。
func (s *Service) PickShortDramaVoice(ctx context.Context, user *model.User, item *model.ShortDramaProject, entityID, voiceID string) error {
	state := readShortDramaState(item)
	_, lines := shortDramaCharacterVoiceInfo(state, entityID)
	text := shortDramaVoiceText(lines, 60, 110)
	if text == "" {
		return BadAuthRequest("这个角色没有台词")
	}
	found := false
	for _, entity := range state.Cast.Entities {
		if entity.ID == entityID && entity.Voice != nil {
			for _, candidate := range entity.Voice.Candidates {
				if candidate.VoiceID == voiceID && candidate.Status == "ready" {
					found = true
				}
			}
		}
	}
	if !found {
		return BadAuthRequest("没有这个声音")
	}
	res, err := s.shortDramaMPS(ctx, "TextToSpeechAsync", map[string]any{"Text": text, "VoiceId": voiceID, "ExtParam": `{"engine":"tts-l1"}`})
	if err != nil {
		return err
	}
	task := planString(res["TaskId"])
	s.updateShortDramaCast(item.ID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		for i := range state.Cast.Entities {
			if state.Cast.Entities[i].ID == entityID && state.Cast.Entities[i].Voice != nil {
				voice := state.Cast.Entities[i].Voice
				voice.Picked, voice.SampleStatus, voice.Sample, voice.SampleSeconds, voice.Error = voiceID, "making", "", 0, ""
			}
		}
	})
	go func(user model.User) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		resource, seconds, message := "", 0.0, ""
		for ctx.Err() == nil {
			time.Sleep(4 * time.Second)
			out, err := s.shortDramaMPS(ctx, "DescribeTextToSpeechAsyncTask", map[string]any{"TaskId": task})
			status := ""
			if out != nil {
				status = planString(out["Status"])
			}
			if status == "processing" || (out != nil && fmt.Sprint(out["ErrorCode"]) == "100") {
				continue
			}
			if status == "success" && planString(out["AudioUrl"]) != "" {
				if saved, err := s.ImportResourceURL(user.ID, planString(out["AudioUrl"]), "", 0, 0, 0); err == nil {
					resource = saved.ID
					var ext struct {
						Duration float64 `json:"duration"`
					}
					_ = json.Unmarshal([]byte(planString(out["ExtInfo"])), &ext)
					seconds = ext.Duration
				} else {
					message = err.Error()
				}
			} else if err != nil {
				message = err.Error()
			} else {
				message = "声音样本没有做好"
			}
			break
		}
		if resource == "" && message == "" {
			message = "声音样本做太久了"
		}
		s.updateShortDramaCast(item.ID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			for i := range state.Cast.Entities {
				voice := state.Cast.Entities[i].Voice
				if state.Cast.Entities[i].ID != entityID || voice == nil || voice.Picked != voiceID {
					continue
				}
				if resource != "" {
					voice.SampleStatus, voice.Sample, voice.SampleSeconds = "ready", resource, seconds
				} else {
					voice.SampleStatus, voice.Error = "failed", message
				}
			}
		})
		if message != "" {
			slog.Warn("short drama voice sample failed", "project", item.ID, "entity", entityID, "error", message)
		}
	}(*user)
	return nil
}
