package app

import (
	"context"
	"log/slog"
	"time"
)

// ElevenLabs（腾讯云 MPS）设计出来的声音每个占一个槽位，一个账号只有 10 个免费，超过要每个 US$1.05 买。
// 我们用的都是设计当下的试听或剪好的参考声音，声音本身之后用不到，所以定期删掉设计超过 2 小时的。
const (
	elevenLabsVoiceCleanupEvery = 30 * time.Minute
	elevenLabsVoiceKeepFor      = 2 * time.Hour
)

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
	voices, _ := res["Voices"].([]any)
	for _, id := range elevenLabsVoicesToDelete(voices, time.Now()) {
		if _, err := s.shortDramaMPS(callCtx, "DeleteVoice", map[string]any{"VoiceId": id, "ExtParam": `{"engine":"tts-l1"}`}); err != nil {
			slog.Warn("elevenlabs voice cleanup: delete failed", "voice", id, "error", err)
			continue
		}
		slog.Info("elevenlabs voice cleanup: deleted", "voice", id)
	}
}

// elevenLabsVoicesToDelete 只挑设计出来的声音（Category design），而且建立超过 2 小时；系统内建的声音不动。
func elevenLabsVoicesToDelete(voices []any, now time.Time) []string {
	out := []string{}
	for _, raw := range voices {
		voice, _ := raw.(map[string]any)
		if planString(voice["Category"]) != "design" {
			continue
		}
		created, err := time.Parse(time.RFC3339, planString(voice["CreatedAt"]))
		if err != nil || now.Sub(created) < elevenLabsVoiceKeepFor {
			continue
		}
		if id := planString(voice["VoiceId"]); id != "" {
			out = append(out, id)
		}
	}
	return out
}
