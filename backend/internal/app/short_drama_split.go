package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// 自动分集（Higgs 的「Splitting into episodes」）：每一集照手册 script.md 第 2 节按片长切一集；
// 剧本还有剩，就自动开下一集，把剩下的交给它，直到剧本用完。

func shortDramaNormLine(line string) string {
	line = strings.NewReplacer("“", "\"", "”", "\"", "‘", "'", "’", "'").Replace(line)
	return strings.ToLower(strings.Join(strings.Fields(line), " "))
}

// shortDramaScriptRemainder 是 source 里排在 episode（这一集的 script.txt）最后一行之后的部分。
func shortDramaScriptRemainder(source, episode string) string {
	var first, last string
	for _, line := range strings.Split(episode, "\n") {
		if norm := shortDramaNormLine(line); norm != "" {
			if first == "" {
				first = norm
			}
			last = norm
		}
	}
	if last == "" {
		return ""
	}
	lines := strings.Split(source, "\n")
	start := 0
	for i, line := range lines {
		if shortDramaNormLine(line) == first {
			start = i
			break
		}
	}
	end := -1
	for i := start; i < len(lines); i++ {
		if shortDramaNormLine(lines[i]) == last {
			end = i
		}
	}
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(strings.Join(lines[end+1:], "\n"))
}

// startShortDramaEpisodeRun 在背景分析第 n 集。
func (s *Service) startShortDramaEpisodeRun(user *model.User, projectID string, n int) {
	ctx, cancel := context.WithTimeout(context.Background(), shortDramaAnalysisTimeout)
	shortDramaRuns.Store(shortDramaRunKey(projectID, n), cancel)
	go func(user model.User) {
		defer cancel()
		defer shortDramaRuns.Delete(shortDramaRunKey(projectID, n))
		s.runShortDramaEpisodeAnalysis(ctx, &user, projectID, n)
	}(*user)
}

// autoNextShortDramaEpisode 这一集分析好后，剧本还有剩就开下一集接着分析。
func (s *Service) autoNextShortDramaEpisode(user *model.User, projectID, folder, source string, next int) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	raw, err := s.ReadSandboxFile(ctx, user, folder+"/script.txt", 4<<20)
	if err != nil {
		return
	}
	rest := shortDramaScriptRemainder(source, string(raw))
	if len([]rune(rest)) < 120 {
		return
	}
	item, err := s.repo.ShortDramaProject(user.ID, projectID)
	if err != nil || item == nil {
		return
	}
	state := readShortDramaState(item)
	if state.slot(next) != nil {
		return
	}
	steps := make([]ShortDramaStep, len(shortDramaEpisodeSteps))
	copy(steps, shortDramaEpisodeSteps)
	for i := range steps {
		steps[i].Status = "waiting"
	}
	steps[0].Status = "running"
	state.More = append(state.More, &ShortDramaEpisodeSlot{
		Number: next, Title: fmt.Sprintf("第 %d 集", next), Script: rest, Rest: true, CreatedAt: time.Now().UTC(),
		Analysis: &ShortDramaAnalysis{Status: "running", Steps: steps, StartedAt: time.Now().UTC()},
	})
	if err := s.saveShortDramaState(item, state); err != nil {
		slog.Warn("short drama auto episode save failed", "project", projectID, "episode", next, "error", err)
		return
	}
	slog.Info("short drama auto episode", "project", projectID, "episode", next, "chars", len([]rune(rest)))
	s.startShortDramaEpisodeRun(user, projectID, next)
}
