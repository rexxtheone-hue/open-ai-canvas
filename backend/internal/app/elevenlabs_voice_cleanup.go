package app

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

// ElevenLabs（腾讯云 MPS）设计出来的声音每个占一个槽位，一个账号只有 10 个免费，超过要每个 US$1.05 买。
// 我们用的都是设计当下的试听或剪好的参考声音，声音本身之后用不到：短剧下载完试听就立刻删，
// 这里每 5 分钟再把漏掉的（例如插件设计的）超过 5 分钟的删掉。
const (
	elevenLabsVoiceCleanupEvery = 5 * time.Minute
	elevenLabsVoiceKeepFor      = 5 * time.Minute
)

// deleteElevenLabsVoice 下载完试听后马上删掉设计出来的声音，不占槽位；删不掉就留给定期清理。
func (s *Service) deleteElevenLabsVoice(ctx context.Context, voiceID string) {
	if voiceID == "" {
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := s.shortDramaMPS(callCtx, "DeleteVoice", map[string]any{"VoiceId": voiceID, "ExtParam": `{"engine":"tts-l1"}`}); err != nil {
		slog.Warn("elevenlabs voice delete failed", "voice", voiceID, "error", err)
	}
}

func (s *Service) startElevenLabsVoiceCleanup(ctx context.Context) {
	s.runWorkerLoop(func(ctx context.Context) {
		ticker := time.NewTicker(elevenLabsVoiceCleanupEvery)
		defer ticker.Stop()
		for {
			s.cleanupElevenLabsVoices(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

func (s *Service) cleanupElevenLabsVoices(ctx context.Context) {
	if _, _, err := s.shortDramaMPSKeys(); err != nil {
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res, err := s.shortDramaMPS(callCtx, "DescribeVoices", map[string]any{"ExtParam": `{"engine":"tts-l1"}`})
	if err != nil {
		slog.Warn("elevenlabs voice cleanup: list failed", "error", err)
		return
	}
	keptIDs, err := s.repo.KeptElevenLabsVoiceIDs()
	if err != nil {
		slog.Warn("elevenlabs voice cleanup: read kept voices failed", "error", err)
		return
	}
	kept := make(map[string]bool, len(keptIDs))
	for _, id := range keptIDs {
		kept[id] = true
	}
	voices, _ := res["Voices"].([]any)
	now := time.Now()
	released, err := s.releasedElevenLabsVoices(voices, now)
	if err != nil {
		slog.Warn("elevenlabs voice cleanup: read keep orders failed", "error", err)
		return
	}
	for _, id := range append(elevenLabsVoicesToDelete(voices, now), released...) {
		if kept[id] {
			continue
		}
		if _, err := s.shortDramaMPS(callCtx, "DeleteVoice", map[string]any{"VoiceId": id, "ExtParam": `{"engine":"tts-l1"}`}); err != nil {
			slog.Warn("elevenlabs voice cleanup: delete failed", "voice", id, "error", err)
			continue
		}
		slog.Info("elevenlabs voice cleanup: deleted", "voice", id)
	}
}

// releasedElevenLabsVoices 挑出本站克隆过的声音（对得上保留声音的扣费记录）；还有用户在用的由调用方跳过。
// 腾讯云账号可能被别的环境共用，所以查不到扣费记录的克隆声音一律不动。
func (s *Service) releasedElevenLabsVoices(voices []any, now time.Time) ([]string, error) {
	ids, names := []string{}, map[string]string{}
	for _, raw := range voices {
		voice, _ := raw.(map[string]any)
		id := planString(voice["VoiceId"])
		if id == "" || planString(voice["Category"]) == "design" || !elevenLabsVoiceExpired(voice, now) {
			continue
		}
		ids = append(ids, id)
		if orderID, ok := strings.CutPrefix(firstNonEmpty(planString(voice["Name"]), planString(voice["VoiceName"])), elevenLabsKeepNamePrefix); ok && orderID != "" {
			names[id] = orderID
		}
	}
	orderIDs := make([]string, 0, len(names))
	for _, orderID := range names {
		orderIDs = append(orderIDs, orderID)
	}
	orders, err := s.repo.ElevenLabsKeepOrders(elevenLabsKeepModelKey, orderIDs, ids)
	if err != nil {
		return nil, err
	}
	ours := map[string]bool{}
	for _, order := range orders {
		ours[order.ID] = true
		if order.ProviderRequestID != "" {
			ours[order.ProviderRequestID] = true
		}
	}
	out := []string{}
	for _, id := range ids {
		if ours[id] || ours[names[id]] {
			out = append(out, id)
		}
	}
	return out, nil
}

func elevenLabsVoiceExpired(voice map[string]any, now time.Time) bool {
	created, err := time.Parse(time.RFC3339, planString(voice["CreatedAt"]))
	return err == nil && now.Sub(created) >= elevenLabsVoiceKeepFor
}

// elevenLabsVoicesToDelete 只挑设计出来的声音（Category design），而且建立超过 5 分钟；系统内建的声音不动。
func elevenLabsVoicesToDelete(voices []any, now time.Time) []string {
	out := []string{}
	for _, raw := range voices {
		voice, _ := raw.(map[string]any)
		if planString(voice["Category"]) != "design" {
			continue
		}
		if !elevenLabsVoiceExpired(voice, now) {
			continue
		}
		if id := planString(voice["VoiceId"]); id != "" {
			out = append(out, id)
		}
	}
	return out
}
