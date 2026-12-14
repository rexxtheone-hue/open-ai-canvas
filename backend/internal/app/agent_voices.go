package app

// list_voices：本人「我的声音」给 seed_audio（tack2ai seed-audio-1.0 OR）当参考音频复刻；预设音色只有 ElevenLabs 文字转语音的。
// seed-audio-1.0 OR 不收音色 ID，所以不列豆包预设音色。

type WorkflowVoice struct {
	ID         string `json:"voice_id"`
	Type       string `json:"voice_type"`
	Name       string `json:"name"`
	Gender     any    `json:"gender"`
	Language   string `json:"language,omitempty"`
	Scene      string `json:"scene,omitempty"`
	PreviewURL string `json:"preview_url,omitempty"`
	// SampleMediaID 是本人声音的原录音：直接放进影片的 audio_references，不用先念一段样本。
	SampleMediaID string  `json:"sample_media_id,omitempty"`
	SampleSeconds float64 `json:"sample_seconds,omitempty"`
	// Model 是这个声音能用的模型（空的是 seed_audio，只有本人声音）；elevenlabs_tts 的声音只能给 ElevenLabs 文字转语音用。
	Model string `json:"model,omitempty"`
	// ElevenLabs 为 true 的本人声音已经保留，seed_audio 和 elevenlabs_tts 都能用。
	ElevenLabs bool `json:"elevenlabs,omitempty"`
}

// WorkflowVoices 先列本人「我的声音」（voice_type element，用样本音频克隆），再列 ElevenLabs 预设音色。
func (s *Service) WorkflowVoices(userID string) ([]WorkflowVoice, error) {
	own, err := s.StudioVoices(userID)
	if err != nil {
		return nil, err
	}
	voices := make([]WorkflowVoice, 0, len(own)+len(elevenLabsVoices))
	for _, voice := range own {
		voices = append(voices, WorkflowVoice{ID: voice.ID, Type: "element", Name: voice.Name, Gender: nil, Scene: "我的声音", SampleMediaID: voice.ResourceID, SampleSeconds: float64(voice.DurationMs) / 1000, ElevenLabs: voice.ElevenLabs})
	}
	voices = append(voices, elevenLabsVoices...)
	return voices, nil
}
