package app

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"yingce/backend/internal/model"
)

const shortDramaMaxScriptRunes = 200000

var shortDramaRatios = map[string]bool{"9:16": true, "21:9": true, "16:9": true, "4:3": true, "3:4": true, "1:1": true}

// shortDramaStyles 与 short-drama 说明书 styles.md 的 15 种画风一致。
var shortDramaStyles = map[string]bool{
	"realism_cinematic": true, "kdrama": true, "k_drama": true, "romcom": true, "nineties": true, "dark_academia": true,
	"anime": true, "painted_25d": true, "classic_2d": true, "painterly_2d": true,
	"furry": true, "classic_3d": true, "painterly_3d": true, "cgi": true, "noir_3d": true,
}

type ShortDramaProjectInput struct {
	Title          *string `json:"title"`
	AspectRatio    *string `json:"aspectRatio"`
	Style          *string `json:"style"`
	ScriptText     *string `json:"scriptText"`
	ScriptFileName *string `json:"scriptFileName"`
	Locale         *string `json:"locale"`
}

// shortDramaNoteLanguage 是给用户看的文字（概要、简介、备注）要用的语言，跟介面语言走；旧项目没存就跟剧本。
func shortDramaNoteLanguage(item *model.ShortDramaProject) string {
	switch readShortDramaState(item).Locale {
	case "en":
		return "in English"
	case "zh":
		return "in Simplified Chinese"
	}
	return "in the language of the script"
}

type ShortDramaProjectView struct {
	model.ShortDramaProject
	ScriptText string          `json:"scriptText"`
	State      json.RawMessage `json:"state,omitempty"`
}

func shortDramaTitleFromFile(name string) string {
	base := strings.TrimSuffix(filepath.Base(strings.TrimSpace(name)), filepath.Ext(name))
	base = strings.Join(strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(base)), " ")
	if base == "" || base == "." {
		return "Untitled drama"
	}
	words := strings.Fields(base)
	for i, word := range words {
		r, size := utf8.DecodeRuneInString(word)
		words[i] = strings.ToUpper(string(r)) + word[size:]
	}
	return strings.Join(words, " ")
}

func (s *Service) applyShortDramaInput(item *model.ShortDramaProject, input ShortDramaProjectInput) error {
	if input.ScriptText != nil {
		text := strings.ReplaceAll(*input.ScriptText, "\r\n", "\n")
		if utf8.RuneCountInString(text) > shortDramaMaxScriptRunes {
			return BadAuthRequest("剧本太长，请分开上传")
		}
		item.ScriptText = text
	}
	if input.Locale != nil {
		if locale := strings.TrimSpace(*input.Locale); locale == "zh" || locale == "en" {
			state := readShortDramaState(item)
			if state.Locale != locale {
				state.Locale = locale
				raw, err := json.Marshal(state)
				if err != nil {
					return err
				}
				item.StateJSON = string(raw)
			}
		}
	}
	if input.ScriptFileName != nil {
		name, err := limitText(*input.ScriptFileName, 200, "文件名太长")
		if err != nil {
			return err
		}
		item.ScriptFileName = name
	}
	if input.Title != nil {
		title, err := limitText(*input.Title, 120, "剧名太长")
		if err != nil {
			return err
		}
		if title != "" {
			item.Title = title
		}
	}
	if item.Title == "" {
		item.Title = shortDramaTitleFromFile(item.ScriptFileName)
	}
	if input.AspectRatio != nil {
		ratio := strings.TrimSpace(*input.AspectRatio)
		if !shortDramaRatios[ratio] {
			return BadAuthRequest("画面比例无效")
		}
		item.AspectRatio = ratio
	}
	if item.AspectRatio == "" {
		item.AspectRatio = "9:16"
	}
	if input.Style != nil {
		style := strings.TrimSpace(*input.Style)
		if !shortDramaStyles[style] {
			return BadAuthRequest("画风无效")
		}
		item.Style = style
	}
	if item.Style == "" {
		item.Style = "realism_cinematic"
	}
	return nil
}

func shortDramaView(item *model.ShortDramaProject) ShortDramaProjectView {
	view := ShortDramaProjectView{ShortDramaProject: *item, ScriptText: item.ScriptText}
	if strings.TrimSpace(item.StateJSON) != "" {
		view.State = json.RawMessage(item.StateJSON)
	}
	return view
}

func (s *Service) ShortDramaProjects(userID string) ([]model.ShortDramaProject, error) {
	return s.repo.ShortDramaProjects(userID)
}

func (s *Service) ShortDramaProject(userID, id string) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(userID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	return shortDramaView(item), nil
}

func (s *Service) CreateShortDramaProject(userID string, input ShortDramaProjectInput) (ShortDramaProjectView, error) {
	if input.ScriptText == nil || strings.TrimSpace(*input.ScriptText) == "" {
		return ShortDramaProjectView{}, BadAuthRequest("剧本是空的，请换一个文件")
	}
	now := time.Now().UTC()
	item := model.ShortDramaProject{ID: newID(), UserID: userID, Status: "draft", Phase: "script", CreatedAt: now, UpdatedAt: now}
	if err := s.applyShortDramaInput(&item, input); err != nil {
		return ShortDramaProjectView{}, err
	}
	if err := s.repo.SaveShortDramaProject(&item); err != nil {
		return ShortDramaProjectView{}, err
	}
	return shortDramaView(&item), nil
}

func (s *Service) UpdateShortDramaProject(userID, id string, input ShortDramaProjectInput) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(userID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	if input.Locale != nil && input.Title == nil && input.ScriptText == nil && input.AspectRatio == nil && input.Style == nil && input.ScriptFileName == nil && readShortDramaState(item).Locale == strings.TrimSpace(*input.Locale) {
		return shortDramaView(item), nil
	}
	if item.Status != "draft" && (input.ScriptText != nil || input.AspectRatio != nil || input.Style != nil) {
		return ShortDramaProjectView{}, BadAuthRequest("剧本分析开始后，剧本、比例和画风就不能再改了")
	}
	if err := s.applyShortDramaInput(item, input); err != nil {
		return ShortDramaProjectView{}, err
	}
	item.UpdatedAt = time.Now().UTC()
	if err := s.repo.SaveShortDramaProject(item); err != nil {
		return ShortDramaProjectView{}, err
	}
	return shortDramaView(item), nil
}

func (s *Service) DeleteShortDramaProject(userID, id string) error {
	item, err := s.repo.ShortDramaProject(userID, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if item == nil {
		return NotFound("项目不存在")
	}
	return s.repo.DeleteShortDramaProject(userID, item.ID)
}
