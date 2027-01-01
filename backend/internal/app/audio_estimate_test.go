package app

import (
	"strings"
	"testing"
)

func TestEstimatedAudioSeconds(t *testing.T) {
	cases := []struct {
		params map[string]any
		text   string
		want   float64
	}{
		{map[string]any{}, "如果恐龙没有灭绝，会怎样？", 3},
		{map[string]any{"duration": 12.2}, "随便", 13},
		{map[string]any{}, "What if dinosaurs never died out", 3},
		{map[string]any{"speech_rate": 100}, "一二三四五六七八九十一二三四五六七八九十一二三四", 3},
		{map[string]any{}, "", 1},
		{map[string]any{"model": "elevenlabs_tts"}, strings.Repeat("字", 305), 85},
		{map[string]any{"model": "seed_audio", "voice_type": "element", "speech_rate": 20}, strings.Repeat("字", 305), 70},
		{map[string]any{"model": "seed_audio", "medias": []any{map[string]any{"role": "audio_references", "value": "x"}}}, strings.Repeat("字", 44), 10},
		{map[string]any{"model": "seed_audio", "voice_type": "preset", "speech_rate": 20}, strings.Repeat("字", 305), 64},
	}
	for _, c := range cases {
		if got := estimatedAudioSeconds(c.params, c.text); got != c.want {
			t.Errorf("estimatedAudioSeconds(%v, %q) = %v, want %v", c.params, c.text, got, c.want)
		}
	}
}
