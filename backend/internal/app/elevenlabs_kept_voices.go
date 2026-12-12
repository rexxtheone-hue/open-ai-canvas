package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// 「我的声音」保留到 ElevenLabs（腾讯云 MPS，引擎 tts-l1）：一次性收费，保留后可以一直用在 ElevenLabs 文字转语音。
// 每个保留的声音占腾讯云一个槽位，所以不能被定期清理删掉。价格是后台里 elevenLabsKeepModelKey 这个隐藏模型的按次价，
// 没有配置、停用或没定价时前台不显示这个功能。
const (
	elevenLabsKeepModelKey = "elevenlabs_voice_keep"
	elevenLabsTTSProtocol  = "tencent-mps-elevenlabs-tts"
	// 任务里只写「my-voice:<我的声音 ID>」，真正的 VoiceId 在发请求前才按本人名下查出来。
	elevenLabsMyVoicePrefix  = "my-voice:"
	elevenLabsKeepMinSeconds = 5
	// 上游的声音名称带扣费记录 ID，定期清理靠它认出本站克隆、但没有保存成功的声音。
	elevenLabsKeepNamePrefix = "my-"
	elevenLabsKeepClaimFor   = 10 * time.Minute
)

// elevenLabsKeepChannel 找到有「保留声音」价格的渠道；功能没开时回传空字串。
func (s *Service) elevenLabsKeepChannel() (string, error) {
	channels, err := s.repo.SystemChannels(false)
	if err != nil {
		return "", err
	}
	for i := range channels {
		if !channels[i].Enabled {
			continue
		}
		models, err := s.repo.ChannelModels(channels[i].ID, false)
		if err != nil {
			return "", err
		}
		for _, m := range models {
			if m.ModelKey == elevenLabsKeepModelKey && m.Enabled && m.PriceConfigured {
				return channels[i].ID, nil
			}
		}
	}
	return "", nil
}

// ElevenLabsKeepPrice 保留一个声音要多少微积分；第二个回传值是这个功能有没有开。
func (s *Service) ElevenLabsKeepPrice(userID string) (int64, bool, error) {
	channelID, err := s.elevenLabsKeepChannel()
	if err != nil || channelID == "" {
		return 0, false, err
	}
	order, err := s.newBillingOrder(userID, "", "preview", channelID, elevenLabsKeepModelKey, "audio", "elevenlabs_voice_keep", 1, tokenBillingEstimate{})
	if err != nil {
		return 0, false, err
	}
	return order.AmountMicrocredits, true, nil
}

// KeepStudioVoiceOnElevenLabs 扣款、把样本克隆成 ElevenLabs 声音、记下 VoiceId；克隆失败就全额退回。
func (s *Service) KeepStudioVoiceOnElevenLabs(ctx context.Context, userID, id string) (StudioVoiceView, error) {
	voice, err := s.repo.StudioVoice(userID, strings.TrimSpace(id))
	if err != nil {
		return StudioVoiceView{}, err
	}
	if voice == nil {
		return StudioVoiceView{}, NotFound("声音不存在")
	}
	resource, err := s.repo.ResourceForUser(userID, voice.ResourceID)
	if err != nil {
		return StudioVoiceView{}, BadAuthRequest("声音样本不存在")
	}
	if voice.ElevenLabsVoiceID != "" {
		return studioVoiceView(*voice, resource), nil
	}
	if resource.DurationMs > 0 && resource.DurationMs < elevenLabsKeepMinSeconds*1000 {
		return StudioVoiceView{}, BadAuthRequest(fmt.Sprintf("样本太短，ElevenLabs 至少要 %d 秒", elevenLabsKeepMinSeconds))
	}
	channelID, err := s.elevenLabsKeepChannel()
	if err != nil {
		return StudioVoiceView{}, err
	}
	if channelID == "" {
		return StudioVoiceView{}, BadAuthRequest("保留到 ElevenLabs 暂时没有开放")
	}
	now := time.Now().UTC()
	claimed, err := s.repo.ClaimStudioVoiceElevenLabs(userID, voice.ID, now, now.Add(-elevenLabsKeepClaimFor))
	if err != nil {
		return StudioVoiceView{}, err
	}
	if !claimed {
		return StudioVoiceView{}, BadAuthRequest("这个声音正在保留，请稍等一下再刷新")
	}
	release := func() {
		if _, err := s.repo.UpdateStudioVoice(userID, voice.ID, map[string]any{"eleven_labs_claimed_at": nil}); err != nil {
			slog.Warn("elevenlabs keep: release failed", "voice", voice.ID, "error", err)
		}
	}
	order, err := s.ReserveProxyBilling(userID, channelID, elevenLabsKeepModelKey, "audio", "elevenlabs_voice_keep", newID(), 1)
	if err != nil {
		release()
		return StudioVoiceView{}, err
	}
	// 已经扣款，用户关掉页面也要做完，不然会扣了钱却没有声音。
	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 90*time.Second)
	defer cancel()
	name := elevenLabsKeepNamePrefix + voice.ID
	if order != nil {
		name = elevenLabsKeepNamePrefix + order.ID
	}
	voiceID, err := s.cloneElevenLabsVoice(callCtx, name, resource)
	if err == nil {
		var saved bool
		saved, err = s.repo.UpdateStudioVoice(userID, voice.ID, map[string]any{"eleven_labs_voice_id": voiceID, "eleven_labs_claimed_at": nil})
		if err == nil && !saved {
			err = errors.New("声音已经被删除")
		}
		if err != nil {
			s.deleteElevenLabsVoice(callCtx, voiceID)
		}
	}
	if err != nil {
		slog.Warn("elevenlabs keep failed", "voice", voice.ID, "error", err)
		release()
		if order != nil {
			if refundErr := s.RefundBilling(order.ID, "保留声音失败："+truncateRunes(err.Error(), 300)); refundErr != nil {
				slog.Error("elevenlabs keep: refund failed", "order", order.ID, "error", refundErr)
				return StudioVoiceView{}, BadAuthRequest("保留失败，积分还没退回，请联系客服")
			}
		}
		return StudioVoiceView{}, BadAuthRequest("ElevenLabs 没有接受这段录音，积分已退回。请换一段清楚、只有一个人说话的录音再试")
	}
	if order != nil {
		if err := s.SettleBilling(order.ID, voiceID); err != nil {
			slog.Error("elevenlabs keep: settle failed", "order", order.ID, "error", err)
			_ = s.MarkBillingUncertain(order.ID, "声音已保留，积分结算失败："+truncateRunes(err.Error(), 300))
		}
	}
	voice.ElevenLabsVoiceID = voiceID
	return studioVoiceView(*voice, resource), nil
}

func (s *Service) cloneElevenLabsVoice(ctx context.Context, name string, resource *model.Resource) (string, error) {
	url, err := s.providerResourceURL(resource, time.Now().Add(time.Hour))
	if err != nil {
		return "", err
	}
	// 不传 Text：试听就是用户自己的样本，不必再付一次合成费。
	res, err := s.shortDramaMPS(ctx, "CloneVoice", map[string]any{
		"AudioUrl":     url,
		"VoiceProfile": map[string]any{"Name": name},
		"ExtParam":     `{"engine":"tts-l1"}`,
	})
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(planString(res["VoiceId"]))
	if id == "" {
		return "", errors.New("没有返回 VoiceId")
	}
	return id, nil
}

// resolveElevenLabsVoice 检查 ElevenLabs 文字转语音用的声音：内建声音直接放行，「my-voice:」换成本人保留的声音，
// 其他一律拒绝，避免有人填别人的 VoiceId。
func (s *Service) resolveElevenLabsVoice(userID string, input *canvasGenerationInput) error {
	if input == nil || input.Mode != "audio" || strings.TrimSpace(input.Config.InterfaceType) != elevenLabsTTSProtocol {
		return nil
	}
	value := strings.TrimSpace(input.Config.AudioVoice)
	if value == "" {
		return nil
	}
	if id, mine := strings.CutPrefix(value, elevenLabsMyVoicePrefix); mine {
		voice, err := s.repo.StudioVoice(userID, id)
		if err != nil {
			return err
		}
		if voice == nil || voice.ElevenLabsVoiceID == "" {
			return BadAuthRequest("这个声音还没有保留到 ElevenLabs，或已经删除，请重新选择声音")
		}
		input.Config.AudioVoice = voice.ElevenLabsVoiceID
		return nil
	}
	for _, preset := range elevenLabsVoices {
		if preset.ID == value {
			return nil
		}
	}
	return BadAuthRequest("没有这个 ElevenLabs 声音，请重新选择声音")
}
