package app

import (
	"fmt"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// save_presenter / list_presenters：顾客同意后，把出镜人物（照片 + 声音）存进自己的角色库和「我的声音」，
// 下次做口播直接选，不用再上传。

type PresenterVoice struct {
	VoiceID       string  `json:"voice_id"`
	Name          string  `json:"name"`
	SampleMediaID string  `json:"sample_media_id"`
	SampleURL     string  `json:"sample_url,omitempty"`
	SampleSeconds float64 `json:"sample_seconds,omitempty"`
}

type PresenterImage struct {
	MediaID string `json:"media_id"`
	URL     string `json:"url,omitempty"`
}

type Presenter struct {
	ID        string           `json:"presenter_id"`
	Name      string           `json:"name"`
	Images    []PresenterImage `json:"images"`
	Voice     *PresenterVoice  `json:"voice"`
	UpdatedAt time.Time        `json:"updated_at"`
}

type SavePresenterInput struct {
	PresenterID   string   `json:"presenter_id"`
	Name          string   `json:"name"`
	ImageMediaIDs []string `json:"image_media_ids"`
	VoiceMediaID  string   `json:"voice_media_id"`
	VoiceID       string   `json:"voice_id"`
}

func (s *Service) presenterResourceID(user *model.User, mediaID string) string {
	mediaID = strings.TrimSpace(mediaID)
	if id, ok := s.MediaResourceID(user, mediaID); ok {
		return id
	}
	return mediaID
}

func (s *Service) presenterView(userID string, item model.StudioCharacter, voices []StudioVoiceView) Presenter {
	view := Presenter{ID: item.ID, Name: item.Name, Images: []PresenterImage{}, UpdatedAt: item.UpdatedAt}
	for _, id := range studioCharacterView(item).ImageResourceIDs {
		if url := s.resourcePublicPath(userID, id); url != "" {
			view.Images = append(view.Images, PresenterImage{MediaID: id, URL: url})
		}
	}
	for _, voice := range voices {
		if item.VoiceID != "" && voice.ID == item.VoiceID {
			view.Voice = &PresenterVoice{VoiceID: voice.ID, Name: voice.Name, SampleMediaID: voice.ResourceID, SampleURL: s.resourcePublicPath(userID, voice.ResourceID), SampleSeconds: float64(voice.DurationMs) / 1000}
		}
	}
	return view
}

// Presenters 列出角色库里的人物，最近更新的在前；照片和声音都已删除的不返回。
func (s *Service) Presenters(user *model.User) ([]Presenter, error) {
	items, err := s.repo.StudioCharacters(user.ID)
	if err != nil {
		return nil, err
	}
	voices, err := s.StudioVoices(user.ID)
	if err != nil {
		return nil, err
	}
	presenters := []Presenter{}
	for _, item := range items {
		if item.Kind != "" && item.Kind != "character" {
			continue
		}
		if view := s.presenterView(user.ID, item, voices); len(view.Images) > 0 || view.Voice != nil {
			presenters = append(presenters, view)
		}
	}
	return presenters, nil
}

// SavePresenter 新建人物，或更新 presenter_id 指定的人物；没给的部分保持原样。
func (s *Service) SavePresenter(user *model.User, input SavePresenterInput) (*Presenter, error) {
	var existing *model.StudioCharacter
	name, id := strings.TrimSpace(input.Name), strings.TrimSpace(input.PresenterID)
	items, err := s.repo.StudioCharacters(user.ID)
	if err != nil {
		return nil, err
	}
	for index, item := range items {
		if item.Kind != "" && item.Kind != "character" {
			continue
		}
		if item.ID == id {
			existing = &items[index]
		} else if name != "" && strings.EqualFold(item.Name, name) {
			return nil, BadAuthRequest(fmt.Sprintf("已经有叫「%s」的人物（presenter_id %s）：请用户换个名字，或确认更新后带上这个 presenter_id", item.Name, item.ID))
		}
	}
	if id != "" && existing == nil {
		return nil, NotFound("找不到这个人物，先用 list_presenters 查看")
	}
	character := StudioCharacterInput{Name: name, Kind: "character"}
	if existing != nil {
		view := studioCharacterView(*existing)
		character.Description, character.VoiceName, character.ImageResourceIDs = view.Description, view.VoiceName, view.ImageResourceIDs
		if name == "" {
			character.Name = view.Name
		}
	}
	if len(input.ImageMediaIDs) > 0 {
		character.ImageResourceIDs = nil
		for _, mediaID := range input.ImageMediaIDs {
			character.ImageResourceIDs = append(character.ImageResourceIDs, s.presenterResourceID(user, mediaID))
		}
	}
	voiceMediaID, voiceID := strings.TrimSpace(input.VoiceMediaID), strings.TrimSpace(input.VoiceID)
	if existing == nil && len(input.ImageMediaIDs) == 0 && voiceMediaID == "" && voiceID == "" {
		return nil, BadAuthRequest("至少要有照片或声音")
	}
	// 先检查人物资料，避免资料有错时留下一个没人用的声音。
	item, err := s.normalizeStudioCharacter(user.ID, character)
	if err != nil {
		return nil, err
	}
	if existing == nil && len(items) >= studioCharacterLimit {
		return nil, BadAuthRequest("角色最多 200 个")
	}
	voices, err := s.StudioVoices(user.ID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	item.ID, item.CreatedAt, item.UpdatedAt = newID(), now, now
	if existing != nil {
		item.ID, item.CreatedAt, item.VoiceID = existing.ID, existing.CreatedAt, existing.VoiceID
	}
	if voiceMediaID != "" {
		resourceID := s.presenterResourceID(user, voiceMediaID)
		voiceID = ""
		for _, voice := range voices {
			if voice.ResourceID == resourceID {
				voiceID = voice.ID
				break
			}
		}
		if voiceID == "" {
			voice, err := s.CreateStudioVoice(user.ID, item.Name, "upload", resourceID, "")
			if err != nil {
				return nil, err
			}
			voices, voiceID = append(voices, voice), voice.ID
		}
	}
	if voiceID != "" {
		found := false
		for _, voice := range voices {
			found = found || voice.ID == voiceID
		}
		if !found {
			return nil, NotFound("找不到这个声音，先用 list_voices 查看")
		}
		item.VoiceID = voiceID
	}
	if err := s.repo.SaveStudioCharacter(&item); err != nil {
		return nil, err
	}
	view := s.presenterView(user.ID, item, voices)
	return &view, nil
}
