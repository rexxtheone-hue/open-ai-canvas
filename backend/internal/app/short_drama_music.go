package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// shortDramaMusicModel 是配乐用的模型（ElevenLabs Music v2.5，腾讯云点播渠道）。
const shortDramaMusicModel = "compose_v2.5"

type shortDramaMusicCue struct {
	ID      string  `json:"id"`
	Prompt  string  `json:"prompt"`
	Seconds float64 `json:"seconds"`
}

// shortDramaGenerateMusic 替剪辑 agent 生成配乐：每段一个请求，用户的 credits 付费，等结果下载到沙盒的 music/edit/<id>.mp3。
func (s *Service) shortDramaGenerateMusic(ctx context.Context, user *model.User, projectID string, episode int, arguments string) string {
	var in struct {
		Cues []shortDramaMusicCue `json:"cues"`
	}
	if err := json.Unmarshal([]byte(arguments), &in); err != nil || len(in.Cues) == 0 {
		return "error: cues is required: [{id, prompt, seconds}]"
	}
	if len(in.Cues) > 10 {
		return "error: at most 10 cues a call"
	}
	items := make([]WorkflowBatchItem, 0, len(in.Cues))
	for i, cue := range in.Cues {
		id := strings.TrimSpace(cue.ID)
		if id == "" || strings.ContainsAny(id, "/ .\\'\"") {
			return fmt.Sprintf("error: cue %d needs a plain id such as m1", i+1)
		}
		in.Cues[i].ID = id
		seconds := int(cue.Seconds + 0.999)
		if seconds < 3 || seconds > 300 {
			return fmt.Sprintf("error: cue %s seconds must be 3 to 300", id)
		}
		prompt := strings.TrimSpace(cue.Prompt)
		if prompt == "" {
			return fmt.Sprintf("error: cue %s has no prompt", id)
		}
		if !strings.Contains(strings.ToLower(prompt), "seconds") {
			prompt = fmt.Sprintf("%s %d seconds long.", prompt, seconds)
		}
		items = append(items, WorkflowBatchItem{Index: i, Params: map[string]any{"model": shortDramaMusicModel, "prompt": prompt, "duration": seconds}})
	}
	jobs := s.SubmitWorkflowBatch(ctx, user, "audio", items)
	type result struct {
		ID      string  `json:"id"`
		Status  string  `json:"status"`
		File    string  `json:"file,omitempty"`
		Credits float64 `json:"credits,omitempty"`
		Error   string  `json:"error,omitempty"`
	}
	results := make([]result, len(in.Cues))
	pending := []WorkflowJob{}
	for i := range in.Cues {
		results[i] = result{ID: in.Cues[i].ID, Status: "failed", Error: "not sent"}
	}
	for _, job := range jobs {
		if job.Index < 0 || job.Index >= len(results) {
			continue
		}
		if job.JobID == "" {
			results[job.Index].Error = firstNonEmptyString(job.Error, "not sent")
			continue
		}
		results[job.Index].Status, results[job.Index].Error = "queued", ""
		pending = append(pending, WorkflowJob{Index: job.Index, JobID: job.JobID})
	}
	folder := shortDramaEpisodeFolder(projectID, episode) + "/edit/drama-work/music/edit"
	deadline := time.Now().Add(5 * time.Minute)
	for len(pending) > 0 && time.Now().Before(deadline) && ctx.Err() == nil {
		time.Sleep(5 * time.Second)
		still := []WorkflowJob{}
		for _, status := range s.WorkflowJobStatuses(ctx, user, pending) {
			if status.Index < 0 || status.Index >= len(results) {
				continue
			}
			r := &results[status.Index]
			if !status.Terminal {
				still = append(still, WorkflowJob{Index: status.Index, JobID: status.JobID})
				continue
			}
			r.Credits = status.Credits
			if status.Status != "succeeded" || len(status.Results) == 0 {
				r.Status, r.Error = "failed", firstNonEmptyString(status.Error, status.Status)
				continue
			}
			file := folder + "/" + r.ID + ".mp3"
			cmd := fmt.Sprintf("mkdir -p %s && curl -sfL -o %s %s && echo OK", shellQuote(folder), shellQuote(file), shellQuote(status.Results[0]))
			out, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: cmd, TimeoutSeconds: 90})
			if err != nil || out == nil || !strings.Contains(out.Stdout, "OK") {
				r.Status, r.Error = "failed", "download failed"
				continue
			}
			r.Status, r.File = "done", "music/edit/"+r.ID+".mp3"
		}
		pending = still
	}
	for _, job := range pending {
		results[job.Index].Status, results[job.Index].Error = "failed", "timed out"
	}
	raw, _ := json.Marshal(map[string]any{"cues": results, "next": "python3 $S/music.py takes edit, then place them as the EDL's music parts"})
	return string(raw)
}
