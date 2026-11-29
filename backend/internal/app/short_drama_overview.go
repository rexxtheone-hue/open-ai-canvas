package app

import (
	"context"
	"encoding/json"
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
	go func(user model.User, projectID, script string) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		channel, channelModel, err := s.shortDramaPreferredModel("haiku-5.5")
		if err != nil {
			channel, channelModel, err = s.shortDramaAgentModel()
		}
		if err != nil {
			return
		}
		config, err := s.resolveProviderConfig(providerConfig{ChannelID: channel.ID, ChannelModelKey: channelModel.ModelKey})
		if err != nil {
			return
		}
		if len(script) > 60000 {
			script = script[:60000]
		}
		callCtx := context.WithValue(ctx, providerAnalyticsKey{}, providerAnalyticsContext{
			Service: s, Billing: s.taskBilling(), UserID: user.ID, ChannelID: channel.ID, Capability: "text",
			Operation: "short_drama_analysis", Model: channelModel.ModelKey, ProxyURL: channel.ProxyURL,
		})
		callCtx = withProtocolRegistry(callCtx, s.protocolRegistry())
		system := `Read the screenplay and answer with one JSON object only, no other text: {"teaser": "two sentences for a viewer, no spoilers of the ending", "genre": "...", "tone": "...", "tropes": ["...", "..."], "setting": "...", "time_period": "..."}. Write every value in the language of the script. genre, tone, setting and time_period are a few words each; tropes are 2 to 4 short genre tropes.`
		stream := true
		canonical := &canonicalAgentRequest{Messages: []map[string]interface{}{{"role": "user", "content": script}}, ToolChoice: "auto", SystemPrompt: system}
		result, err := runAgentToolTask(callCtx, canvasGenerationInput{Mode: "text", Config: config, Metadata: map[string]interface{}{}, AgentRequests: &agentToolRequests{Canonical: canonical}, TextOptions: canvasTextOptions{Stream: &stream, MaxOutputTokens: 1000}})
		if err != nil {
			slog.Warn("short drama overview failed", "project", projectID, "error", err)
			shortDramaOverviewFilling.Delete(projectID)
			return
		}
		text, _ := result["text"].(string)
		start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
		if start < 0 || end <= start {
			return
		}
		var out struct {
			Teaser     string   `json:"teaser"`
			Genre      string   `json:"genre"`
			Tone       string   `json:"tone"`
			Tropes     []string `json:"tropes"`
			Setting    string   `json:"setting"`
			TimePeriod string   `json:"time_period"`
		}
		if json.Unmarshal([]byte(text[start:end+1]), &out) != nil || strings.TrimSpace(out.Teaser) == "" {
			return
		}
		s.updateShortDramaAnalysis(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			if strings.TrimSpace(state.Analysis.Overview.Teaser) != "" {
				return
			}
			state.Analysis.Overview = ShortDramaOverview{Teaser: strings.TrimSpace(out.Teaser), Genre: out.Genre, Tone: out.Tone, Tropes: out.Tropes, Setting: out.Setting, TimePeriod: out.TimePeriod}
		})
	}(*user, item.ID, item.ScriptText)
}
