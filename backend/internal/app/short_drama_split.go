package app

import (
	"context"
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

// shortDramaRestOfScript 是第 last 集之后、上传剧本还没做的部分（交给 agent 读，它判断是不是剧情）。
func (s *Service) shortDramaRestOfScript(item *model.ShortDramaProject, state ShortDramaState, last int) (string, error) {
	source := item.ScriptText
	if last > 1 {
		slot := state.slot(last)
		if slot == nil || !slot.Rest {
			return "", BadAuthRequest("上一集不是从上传的剧本接下来的，请贴上这一集的剧本")
		}
		source = slot.Script
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	raw, err := s.ReadSandboxFile(ctx, &model.User{ID: item.UserID}, shortDramaEpisodeFolder(item.ID, last)+"/script.txt", 4<<20)
	if err != nil {
		return "", BadAuthRequest("读不到上一集的剧本，请贴上这一集的剧本")
	}
	rest := shortDramaScriptRemainder(source, string(raw))
	if strings.TrimSpace(rest) == "" {
		return "", BadAuthRequest("剧本已经做完了，后面没有可以拍的剧情。")
	}
	return rest, nil
}
