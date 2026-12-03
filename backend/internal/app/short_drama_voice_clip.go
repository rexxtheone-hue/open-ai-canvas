package app

import (
	"encoding/json"
	"fmt"
	"strings"
)

// shortDramaMaxVoiceSeconds 是 Seedance 一段能带的参考音频总长。
const shortDramaMaxVoiceSeconds = 15.0

// withShortDramaVoices 在送出第 clipN 段之前：这一段说话的角色有做好的声音，就把声音样本附成参考音频，
// 并在提示词每句台词的声音卡前写明「in the voice of audio K」。不改存着的参数。
// 只附提示词里真的指得到的声音，数量和顺序一一对上；合计超过 15 秒的就不附（那个人仍靠声音卡）。
func withShortDramaVoices(params map[string]any, state ShortDramaState, clipN int) map[string]any {
	if params == nil || state.Cast == nil {
		return params
	}
	var plan struct {
		Characters []map[string]any `json:"characters"`
		Clips      []struct {
			N     int `json:"n"`
			Audio []struct {
				Who any `json:"who"`
			} `json:"audio"`
		} `json:"clips"`
	}
	if json.Unmarshal(state.Plan, &plan) != nil {
		return params
	}
	cards := map[string]string{}
	for _, c := range plan.Characters {
		cards[planString(c["id"])] = planString(c["voice"])
	}
	speakers := []string{}
	for _, clip := range plan.Clips {
		if clip.N != clipN {
			continue
		}
		for _, line := range clip.Audio {
			who := fmt.Sprint(line.Who)
			if who != "" && who != "<nil>" && !containsString(speakers, who) {
				speakers = append(speakers, who)
			}
		}
	}
	if len(speakers) == 0 {
		return params
	}
	out, _ := attachShortDramaVoices(params, speakers, cards, func(who string) (string, float64, bool) {
		speaker := shortDramaEntityAt(state.Cast.Entities, "character", who)
		if speaker == nil {
			return "", 0, false
		}
		voice := shortDramaVoiceOwner(state.Cast.Entities, speaker).Voice
		if voice == nil || voice.Sample == "" || voice.SampleStatus != "ready" {
			return "", 0, false
		}
		return voice.Sample, voice.SampleSeconds, true
	})
	return out
}

// attachShortDramaVoices 把说话的人的声音样本附成参考音频，提示词里每张声音卡前写明「in the voice of audio K」。
// 只附提示词里找得到声音卡的人，合计不超过 15 秒；回传新的参数和附上的人（按音频顺序）。
func attachShortDramaVoices(params map[string]any, speakers []string, cards map[string]string, sample func(who string) (string, float64, bool)) (map[string]any, []string) {
	prompt := planString(params["prompt"])
	medias, _ := params["medias"].([]any)
	audioIndex := 0
	for _, raw := range medias {
		if media, ok := raw.(map[string]any); ok && strings.Contains(planString(media["role"]), "audio") {
			audioIndex++
		}
	}
	added := []any{}
	attached := []string{}
	total := 0.0
	for _, who := range speakers {
		card := cards[who]
		if card == "" || !strings.Contains(prompt, card) {
			continue
		}
		id, seconds, ok := sample(who)
		if !ok || id == "" {
			continue
		}
		if seconds <= 0 {
			seconds = 7
		}
		if total+seconds > shortDramaMaxVoiceSeconds {
			continue
		}
		audioIndex++
		total += seconds
		prompt = strings.ReplaceAll(prompt, card, fmt.Sprintf("in the voice of audio %d, %s", audioIndex, card))
		added = append(added, map[string]any{"value": id, "role": "audio_references"})
		attached = append(attached, who)
	}
	if len(added) == 0 {
		return params, nil
	}
	out := map[string]any{}
	for key, value := range params {
		out[key] = value
	}
	out["prompt"] = prompt
	out["medias"] = append(append([]any{}, medias...), added...)
	return out, attached
}
