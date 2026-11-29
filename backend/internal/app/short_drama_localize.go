package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"

	"yingce/backend/internal/model"
)

// 给用户看的字（剧集设定、标签、每集的名字和简介）跟着用户的介面语言：
// 介面语言换了、或旧项目是用别的语言写的，读项目时在背景翻一次存回去，之后不再重翻。

var shortDramaLocalizing sync.Map

func shortDramaHasHan(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// shortDramaNeedsLocale 是这段字不是目标语言（英文介面看到中文，中文介面看到没有中文的英文句子）。
func shortDramaNeedsLocale(text, locale string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if locale == "en" {
		return shortDramaHasHan(text)
	}
	return !shortDramaHasHan(text) && strings.IndexFunc(text, unicode.IsLetter) >= 0
}

// shortDramaLocaleTexts 收集要翻的字，key 对回 state 里的位置。
func shortDramaLocaleTexts(state ShortDramaState, locale string) map[string]string {
	out := map[string]string{}
	add := func(key, text string) {
		if shortDramaNeedsLocale(text, locale) {
			out[key] = text
		}
	}
	if state.Analysis != nil {
		o := state.Analysis.Overview
		add("teaser", o.Teaser)
		add("genre", o.Genre)
		add("tone", o.Tone)
		add("setting", o.Setting)
		add("time_period", o.TimePeriod)
		for i, trope := range o.Tropes {
			add(fmt.Sprintf("trope.%d", i), trope)
		}
	}
	if state.Episode != nil {
		add("ep1.title", state.Episode.Title)
		add("ep1.synopsis", state.Episode.Synopsis)
	}
	for _, slot := range state.More {
		if slot == nil {
			continue
		}
		add(fmt.Sprintf("slot.%d.title", slot.Number), slot.Title)
		add(fmt.Sprintf("slot.%d.synopsis", slot.Number), slot.Synopsis)
		if slot.Episode != nil {
			add(fmt.Sprintf("slot.%d.episode.synopsis", slot.Number), slot.Episode.Synopsis)
		}
	}
	return out
}

func applyShortDramaLocale(state *ShortDramaState, done map[string]string) {
	pick := func(key string, target *string) {
		if text := strings.TrimSpace(done[key]); text != "" {
			*target = text
		}
	}
	if state.Analysis != nil {
		o := &state.Analysis.Overview
		pick("teaser", &o.Teaser)
		pick("genre", &o.Genre)
		pick("tone", &o.Tone)
		pick("setting", &o.Setting)
		pick("time_period", &o.TimePeriod)
		for i := range o.Tropes {
			pick(fmt.Sprintf("trope.%d", i), &o.Tropes[i])
		}
	}
	if state.Episode != nil {
		pick("ep1.title", &state.Episode.Title)
		pick("ep1.synopsis", &state.Episode.Synopsis)
	}
	for _, slot := range state.More {
		if slot == nil {
			continue
		}
		pick(fmt.Sprintf("slot.%d.title", slot.Number), &slot.Title)
		pick(fmt.Sprintf("slot.%d.synopsis", slot.Number), &slot.Synopsis)
		if slot.Episode != nil {
			pick(fmt.Sprintf("slot.%d.episode.synopsis", slot.Number), &slot.Episode.Synopsis)
		}
	}
}

// localizeShortDrama 读项目时：介面语言跟已写好的字不一样，就在背景翻一次。
func (s *Service) localizeShortDrama(user *model.User, item *model.ShortDramaProject) {
	state := readShortDramaState(item)
	locale := state.Locale
	if (locale != "en" && locale != "zh") || state.LocalizedTo == locale {
		return
	}
	texts := shortDramaLocaleTexts(state, locale)
	if _, busy := shortDramaLocalizing.LoadOrStore(item.ID, true); busy {
		return
	}
	go func(user model.User, projectID string) {
		defer shortDramaLocalizing.Delete(projectID)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		done := map[string]string{}
		if len(texts) > 0 {
			language := map[string]string{"en": "English", "zh": "Simplified Chinese"}[locale]
			system := `You translate the labels and summaries of a short drama project for its viewer. The user sends a JSON object; answer with one JSON object only, no other text, with the same keys, each value written in ` + language + `. Keep names of people and places as they are; a food or place word that viewers know by its local name (for example sambal, nasi lemak) may stay. Keep each value about as short as the original: a title stays a short title, a genre a few words.`
			out, err := s.translateShortDramaTexts(ctx, &user, texts, system)
			if err != nil {
				slog.Warn("short drama localize failed", "project", projectID, "error", err)
				return
			}
			done = out
		}
		current, err := s.repo.ShortDramaProject(user.ID, projectID)
		if err != nil || current == nil {
			return
		}
		next := readShortDramaState(current)
		if next.Locale != locale {
			return
		}
		applyShortDramaLocale(&next, done)
		next.LocalizedTo = locale
		if err := s.saveShortDramaState(current, next); err != nil {
			slog.Warn("short drama localize save failed", "project", projectID, "error", err)
		}
	}(*user, item.ID)
}

// shortDramaSynopsis 只留简介本身：agent 结束时常把工作说明接在后面（空一行之后），那些不给用户看。
func shortDramaSynopsis(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if i := strings.Index(text, "\n\n"); i >= 0 {
		text = strings.TrimSpace(text[:i])
	}
	return text
}
