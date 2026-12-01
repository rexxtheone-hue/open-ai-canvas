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
	"regexp"
	"strings"
	"time"
	"unicode"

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
// 12 岁以下也不锁：ElevenLabs 不做小孩的声音（描述或试听文字像小孩就以安全规则挡下），交给影片模型照声音卡生成。
func shortDramaNeedsVoice(entities []ShortDramaCastEntity, entity *ShortDramaCastEntity, clips map[string]map[string]bool) bool {
	owner := shortDramaVoiceOwner(entities, entity)
	if shortDramaVoiceBand(owner.Age) == 0 {
		return false
	}
	if clips == nil {
		return true
	}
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
				if shortDramaVoiceBand(entity.Age) == 0 {
					return BadAuthRequest("小孩的声音不另外设计，生成片段时照声音卡生成")
				}
				return BadAuthRequest("这个角色只在一段片段里说话，不用设计声音")
			}
		}
	}
	card, lines := shortDramaCharacterVoiceInfo(state, entityID)
	if card == "" {
		return BadAuthRequest("这个角色没有声音卡")
	}
	if len(lines) == 0 {
		return BadAuthRequest("这个角色没有台词，用不到声音")
	}
	if _, _, err := s.shortDramaMPSKeys(); err != nil {
		return err
	}
	age, setting := "", ""
	if state.Cast != nil {
		if entity := shortDramaEntityAt(state.Cast.Entities, "character", entityID); entity != nil {
			age = entity.Age
		}
	}
	if state.Analysis != nil {
		setting = state.Analysis.Overview.Setting
	}
	prompt, preview := shortDramaVoiceDesign(age, shortDramaCharacterSex(state, entityID), card, shortDramaVoiceLanguage(lines), setting)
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
		samples := map[string][2]any{}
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
					if sample, seconds, err := s.shortDramaCutVoiceSample(ctx, &user, url); err == nil {
						samples[next.VoiceID] = [2]any{sample, seconds}
					} else {
						slog.Warn("short drama voice cut failed", "project", projectID, "entity", entityID, "error", err)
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
							// 设计好就直接剪成 7 秒当参考声音，不用再选、再念一次。
							if sample, ok := samples[next.VoiceID]; ok {
								entity.Voice.Picked, entity.Voice.SampleStatus, entity.Voice.Error = next.VoiceID, "ready", ""
								entity.Voice.Sample, entity.Voice.SampleSeconds = sample[0].(string), sample[1].(float64)
							}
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

var (
	shortDramaSpeakerTag = regexp.MustCompile(`^\s*[^：:\s]{1,16}(?:（[^）]*）|\([^)]*\))?\s*[：:]\s*`)
	shortDramaStageNote  = regexp.MustCompile(`（[^）]*）|\([^)]*\)|\[[^\]]*\]`)
	shortDramaNarrator   = regexp.MustCompile(`(?i)^\s*(旁白|画外音|narrator|narration|v\.?o\.?)`)
)

// shortDramaVoiceLanguage 看这个角色的台词说哪种语言：拿掉「阿杰：」这种名字、括号里的舞台指示和旁白之后，
// 中文字多就是 zh，否则看马来文常用字分 ms 或 en。台词只用来判断语言，试听念的是固定的默认文字。
func shortDramaVoiceLanguage(lines []string) string {
	hanChars, latinChars, malay := 0, 0, 0
	for _, line := range lines {
		if shortDramaNarrator.MatchString(line) {
			continue
		}
		text := shortDramaSpeakerTag.ReplaceAllString(line, "")
		text = strings.TrimSpace(shortDramaStageNote.ReplaceAllString(text, ""))
		for _, r := range text {
			switch {
			case unicode.Is(unicode.Han, r):
				hanChars++
			case unicode.IsLetter(r) && r < 0x250:
				latinChars++
			}
		}
		for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
			if shortDramaMalayWords[word] {
				malay++
			}
		}
	}
	switch {
	case hanChars == 0 && latinChars == 0:
		return "en"
	case hanChars*3 >= latinChars:
		return "zh"
	case malay >= 2:
		return "ms"
	}
	return "en"
}

var shortDramaMalayWords = map[string]bool{"saya": true, "aku": true, "kamu": true, "awak": true, "dia": true, "kita": true, "kami": true, "tak": true, "tidak": true, "ni": true, "ini": true, "itu": true, "tu": true, "nak": true, "dah": true, "sudah": true, "boleh": true, "balik": true, "abang": true, "kakak": true, "adik": true, "atuk": true, "nenek": true, "mak": true, "ayah": true, "terima": true, "kasih": true, "apa": true, "kenapa": true, "nanti": true, "selalu": true, "cakap": true, "dengan": true, "untuk": true, "yang": true, "dan": true, "kan": true, "lah": true}

// 设计声音用的默认试听文字：语气平稳、日常、没有人名和数字，ElevenLabs 要求至少 100 个字。小孩用小孩会说的内容。
var shortDramaVoiceScripts = map[string][2]string{
	"zh": {
		"今天早上下了一点雨，空气很清新。我先去巷口买了早餐，顺便跟隔壁的阿姨聊了几句。她说最近家里很热闹，孩子们都回来了。我听了也很开心，觉得日子虽然平凡，但是只要大家都平平安安的，就已经很好了。等一下我还要去市场买菜，晚上一起吃饭吧。",
		"今天放学以后，我和朋友去河边玩，我们看到好多小鱼在水里游来游去。我想抓一条回家给妈妈看，可是它们游得太快了！后来天快黑了，我们就赶快跑回家。妈妈问我去哪里了，我说我们在河边看小鱼。我还跟妈妈说，明天放学以后我还要再去一次，这次我要带一个小桶。",
	},
	"ms": {
		"Pagi tadi hujan sedikit, jadi udara terasa sejuk dan segar. Saya singgah di kedai hujung jalan untuk beli sarapan, dan sempat berbual dengan jiran sebelah. Katanya rumah dia meriah sekarang sebab anak-anak semua dah balik. Saya pun rasa gembira dengar cerita dia. Nanti petang kita makan sama-sama, ya?",
		"Hari ini lepas sekolah, saya pergi main dekat sungai dengan kawan-kawan. Kami nampak banyak ikan kecil berenang ke sana sini. Saya nak tangkap satu untuk tunjuk dekat mak, tapi ikan tu laju sangat! Bila hari dah nak gelap, kami cepat-cepat lari balik rumah.",
	},
	"en": {
		"It rained a little this morning, so the air feels cool and fresh. I stopped by the shop at the end of the road for breakfast and had a quick chat with the neighbour next door. She said the house is lively again because the children are all home. I was happy to hear it. Let's have dinner together tonight, all right?",
		"After school today, I went to play by the river with my friends. We saw lots of little fish swimming everywhere. I wanted to catch one to show my mum, but they were way too fast! When it started getting dark, we ran all the way home, and I told my mum I want to go again tomorrow.",
	},
}

// shortDramaMinorWords 未成年角色的声音卡里会被 ElevenLabs 挡下的字眼。
var shortDramaMinorWords = regexp.MustCompile(`(?i)\b(\d+[- ]year[- ]old|child(ren)?('s)?|kids?('s)?|boys?('s)?|girls?('s)?|teen(ager)?s?('s)?|teenage|little|young|minor)\b,?\s*`)

var shortDramaVoiceLanguageNames = map[string]string{"zh": "Mandarin Chinese", "ms": "Malay", "en": "English"}

// shortDramaVoiceDesign 设计声音的描述和试听文字：年龄和性别在最前面，再接声音卡，最后是语言和口音。
func shortDramaVoiceDesign(age, sex, card, language, setting string) (string, string) {
	scripts := shortDramaVoiceScripts[language]
	if scripts[0] == "" {
		language, scripts = "en", shortDramaVoiceScripts["en"]
	}
	text := scripts[0]
	if years := shortDramaAgeYears(age); years > 0 && years < 18 {
		if years <= 12 {
			text = scripts[1]
		}
		card = shortDramaMinorWords.ReplaceAllString(card, "")
	}
	accent := "a natural native speaker of " + shortDramaVoiceLanguageNames[language]
	if setting = strings.TrimSpace(setting); setting != "" {
		accent += ", with the everyday accent of " + firstRunes(setting, 80)
	}
	parts := []string{}
	if who := shortDramaVoiceWho(age, sex); who != "" {
		parts = append(parts, who)
	}
	if card = strings.TrimSpace(card); card != "" {
		card = strings.TrimSuffix(card, ".")
		parts = append(parts, strings.ToUpper(card[:1])+card[1:]+".")
	}
	parts = append(parts, strings.ToUpper(accent[:1])+accent[1:]+". Calm, clear, natural speech; no music, no background noise.")
	return strings.Join(parts, " "), text
}

// shortDramaCharacterSex 计划里这个角色的性别（profile.sex：man / woman）。
func shortDramaCharacterSex(state ShortDramaState, id string) string {
	for _, n := range shortDramaEpisodeNumbers(state) {
		var plan struct {
			Characters []struct {
				ID      string `json:"id"`
				Profile struct {
					Sex string `json:"sex"`
				} `json:"profile"`
			} `json:"characters"`
		}
		if json.Unmarshal(episodeView(state, n).Plan, &plan) != nil {
			continue
		}
		for _, c := range plan.Characters {
			if c.ID == id && c.Profile.Sex != "" {
				return strings.ToLower(c.Profile.Sex)
			}
		}
	}
	return ""
}

// shortDramaVoiceWho 声音描述的开头写明几岁、男女；小孩要写清楚还没变声，不然会做成年轻大人的声音。
func shortDramaVoiceWho(age, sex string) string {
	years := shortDramaAgeYears(age)
	female := strings.HasPrefix(sex, "woman") || strings.HasPrefix(sex, "female") || strings.HasPrefix(sex, "girl")
	switch {
	// 未成年：ElevenLabs 会挡下「设计真实小孩的声音」（写了年龄或 child、boy、girl 就 403），所以只描述声音本身。
	case years > 0 && years <= 12:
		return "A very high-pitched, light, small and bright voice with no depth or bass at all, soft and airy, quick and playful; the voice has not dropped."
	// 青少年也一样：写「还没变完声」「不成熟」等于在说未成年，只写音色（比成年人轻、亮、薄一点）。
	case years >= 13 && years <= 17:
		if female {
			return "A light, bright and clear voice, slightly thin and airy, lively and fresh, with a casual everyday tone."
		}
		return "A light, clear tenor voice, higher and lighter than a deep male voice, slightly breathy, casual and relaxed."
	case years >= 18:
		person := "man"
		if female {
			person = "woman"
		}
		return fmt.Sprintf("The voice of %s %s %s.", articleFor(age), strings.TrimSpace(age), person)
	}
	return ""
}

// shortDramaCutVoiceSample 把设计好的试听剪成大约 7 秒（在 4.5 到 7.5 秒之间最后一个停顿处切，找不到就在 7 秒切），存成参考声音。
func (s *Service) shortDramaCutVoiceSample(ctx context.Context, user *model.User, url string) (string, float64, error) {
	name := fmt.Sprintf("voice-%d", time.Now().UnixNano())
	dir := "~/short-drama/voices"
	command := fmt.Sprintf(`mkdir -p %[1]s && cd %[1]s && curl -sfL -o %[2]s.src %[3]s && `+
		`END=$(ffmpeg -hide_banner -i %[2]s.src -af silencedetect=noise=-35dB:d=0.2 -f null - 2>&1 | python3 -c "import sys,re; s=[float(x) for x in re.findall(r'silence_start: ([0-9.]+)', sys.stdin.read())]; c=[x for x in s if 4.5<=x<=7.5]; print(round(max(c)+0.1,2) if c else 7.0)") && `+
		`FADE=$(python3 -c "print(max(0.0, $END-0.12))") && `+
		`ffmpeg -hide_banner -loglevel error -y -i %[2]s.src -t $END -af "afade=t=out:st=$FADE:d=0.12" -ac 1 -ar 44100 -b:a 128k %[2]s.mp3 && rm -f %[2]s.src && echo "CUT_OK $END"`,
		shellPath(dir), name, shellQuote(url))
	out, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: command, TimeoutSeconds: 90})
	if err != nil {
		return "", 0, err
	}
	var seconds float64
	if i := strings.Index(out.Stdout, "CUT_OK "); i < 0 || func() bool { _, e := fmt.Sscanf(out.Stdout[i+7:], "%g", &seconds); return e != nil }() {
		return "", 0, fmt.Errorf("声音剪不开：%s", firstRunes(out.Stderr+out.Stdout, 200))
	}
	data, err := s.ReadSandboxFile(ctx, user, dir+"/"+name+".mp3", 10<<20)
	if err != nil {
		return "", 0, err
	}
	size := int64(len(data))
	day, err := s.reserveUserUploadQuota(user.ID, size)
	if err != nil {
		return "", 0, err
	}
	resource, stored, err := s.storeResource(user.ID, "audio", name+".mp3", "audio/mpeg", size, 0, 0, int64(seconds*1000), bytes.NewReader(data), nil, false)
	if err != nil || !stored {
		s.releaseUserUploadQuota(user.ID, day, size)
	} else {
		s.commitUserUploadQuota(user.ID, size)
	}
	if err != nil {
		return "", 0, err
	}
	return resource.ID, seconds, nil
}
