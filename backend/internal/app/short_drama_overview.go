package app

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/model"
)

// shortDramaOverviewFilling 记下正在补剧集设定的项目，同一个项目只补一次。
var shortDramaOverviewFilling sync.Map

// fillShortDramaOverview 在分析完成但剧集设定空着时，用一次便宜模型从剧本补上（简介、类型、调性、套路、背景、时代）。
func (s *Service) fillShortDramaOverview(user *model.User, item *model.ShortDramaProject) {
	if item.Status != "analyzed" || strings.TrimSpace(item.ScriptText) == "" {
		return
	}
	state := readShortDramaState(item)
	if state.Analysis == nil || strings.TrimSpace(state.Analysis.Overview.Teaser) != "" {
		return
	}
	if _, busy := shortDramaOverviewFilling.LoadOrStore(item.ID, true); busy {
		return
	}
	language := shortDramaNoteLanguage(item)
	go func(user model.User, projectID, script string) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		overview, err := s.shortDramaOverviewFromScript(ctx, &user, script, language)
		if err != nil {
			// 失败不马上重试（页面每 3 秒轮询），服务重启后才会再补一次。
			slog.Warn("short drama overview failed", "project", projectID, "error", err)
			return
		}
		s.updateShortDramaAnalysis(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			if strings.TrimSpace(state.Analysis.Overview.Teaser) != "" {
				return
			}
			state.Analysis.Overview = overview
		})
	}(*user, item.ID, item.ScriptText)
}
