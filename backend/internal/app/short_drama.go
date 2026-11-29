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
	if item.Status == "analyzed" && input.Style != nil && input.ScriptText == nil && input.AspectRatio == nil {
		return s.changeShortDramaStyle(item, strings.TrimSpace(*input.Style))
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

// changeShortDramaStyle 分析完以后改画风：只在还没生成任何角色、场景图之前可以改；
// 改了以后角色与场景的画面描述要照新画风重写（回到第 1 步，再按「继续到角色与场景」，不扣积分）。
func (s *Service) changeShortDramaStyle(item *model.ShortDramaProject, style string) (ShortDramaProjectView, error) {
	if style == "" || style == item.Style {
		return shortDramaView(item), nil
	}
	state := readShortDramaState(item)
	if state.Cast != nil {
		if state.Cast.Status == "preparing" {
			return ShortDramaProjectView{}, BadAuthRequest("角色与场景正在准备，等它好了再改画风")
		}
		for _, entity := range state.Cast.Entities {
			if entity.Face != nil || entity.Outfit != nil || entity.Sheet != nil || entity.Image != nil {
				return ShortDramaProjectView{}, BadAuthRequest("已经生成了角色或场景的图，改画风要全部重做，现在不能直接改")
			}
		}
	}
	for _, slot := range state.More {
		if slot.Analysis != nil && slot.Analysis.Status == "running" {
			return ShortDramaProjectView{}, BadAuthRequest("还有一集在分析，等它好了再改画风")
		}
	}
	probe := *item
	if err := s.applyShortDramaInput(&probe, ShortDramaProjectInput{Style: &style}); err != nil {
		return ShortDramaProjectView{}, err
	}
	item.Style = probe.Style
	restyle := func(raw json.RawMessage) json.RawMessage {
		var plan map[string]any
		if len(raw) == 0 || json.Unmarshal(raw, &plan) != nil {
			return raw
		}
		plan["style_id"], plan["style"] = item.Style, shortDramaStyleKind(item.Style)
		out, err := json.Marshal(plan)
		if err != nil {
			return raw
		}
		return out
	}
	state.Plan = restyle(state.Plan)
	for _, slot := range state.More {
		slot.Plan = restyle(slot.Plan)
	}
	state.Cast = nil
	item.Phase = "script"
	if err := s.saveShortDramaState(item, state); err != nil {
		return ShortDramaProjectView{}, err
	}
	return shortDramaView(item), nil
}
