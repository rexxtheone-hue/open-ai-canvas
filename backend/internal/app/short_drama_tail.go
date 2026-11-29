package app

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"yingce/backend/internal/model"
)

// 同一场、紧接着的下一段：等上一段生成好、文件检查通过，截它最后一格当参考图（参考生，不是首尾帧），
// 让下一段接得上人站的位置、光线和场景。参考图不加钱，不像延续要把整段上一段影片送去计费。

// shortDramaAfterReady 是上一段生成好、文件检查也没问题、有影片。
func shortDramaAfterReady(parent *ShortDramaClip) bool {
	return parent != nil && parent.Take != nil && parent.Take.Status == "succeeded" && parent.Take.Check == "" && len(parent.Take.Resources) > 0
}

// shortDramaTailFrame 在沙盒里截影片最后一格，存成用户的图片素材，回传素材 ID。
func (s *Service) shortDramaTailFrame(ctx context.Context, user *model.User, videoResource string) (string, error) {
	url := s.resourcePublicPath(user.ID, videoResource)
	if url == "" {
		return "", fmt.Errorf("上一段的影片读不到")
	}
	dir := "~/short-drama/tail-frames"
	name := videoResource + ".jpg"
	command := fmt.Sprintf("mkdir -p %[1]s && cd %[1]s && curl -sfL -A 'Mozilla/5.0 OmniMuseSandbox/1.0' -o %[2]s.mp4 %[3]s && ffmpeg -v error -y -sseof -0.15 -i %[2]s.mp4 -frames:v 1 -q:v 2 %[4]s && rm -f %[2]s.mp4 && test -s %[4]s && echo TAIL_OK",
		shellPath(dir), videoResource, shellQuote(url), name)
	out, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: command, TimeoutSeconds: 110})
	if err != nil {
		return "", err
	}
	if !strings.Contains(out.Stdout, "TAIL_OK") {
		return "", fmt.Errorf("截不到上一段的最后一格：%s", firstRunes(out.Stderr+out.Stdout, 200))
	}
	data, err := s.ReadSandboxFile(ctx, user, dir+"/"+name, 20<<20)
	if err != nil {
		return "", err
	}
	width, height := imageDimensions(data)
	size := int64(len(data))
	day, err := s.reserveUserUploadQuota(user.ID, size)
	if err != nil {
		return "", err
	}
	resource, stored, err := s.storeResource(user.ID, "image", "tail-"+name, "image/jpeg", size, width, height, 0, bytes.NewReader(data), nil, false)
	if err != nil || !stored {
		s.releaseUserUploadQuota(user.ID, day, size)
	} else {
		s.commitUserUploadQuota(user.ID, size)
	}
	if err != nil {
		return "", err
	}
	return resource.ID, nil
}

// withShortDramaTailFrame 把尾帧加成下一张参考图，并在提示词的参考图清单后面写明它是什么。不改存着的参数。
func withShortDramaTailFrame(params map[string]any, frame string) map[string]any {
	out := map[string]any{}
	for key, value := range params {
		out[key] = value
	}
	medias, _ := params["medias"].([]any)
	images := 0
	for _, raw := range medias {
		if media, ok := raw.(map[string]any); ok && strings.Contains(planString(media["role"]), "image") {
			images++
		}
	}
	line := fmt.Sprintf("Image reference %d (the previous shot's last frame): this clip picks up from this moment, with the same positions, light and set. It is not a reference for any face, hair or costume.", images+1)
	lines := strings.Split(planString(params["prompt"]), "\n")
	at := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "Image reference ") {
			at = i
		}
	}
	if at < 0 {
		lines = append([]string{line}, lines...)
	} else {
		lines = append(lines[:at+1], append([]string{line}, lines[at+1:]...)...)
	}
	out["prompt"] = strings.Join(lines, "\n")
	out["medias"] = append(append([]any{}, medias...), map[string]any{"value": frame, "role": "image_references"})
	return out
}

// submitShortDramaAfter 送出接在上一段后面的这一段；上一段还没好就标成 waiting。
func (s *Service) submitShortDramaAfter(ctx context.Context, user *model.User, state ShortDramaState, clip *ShortDramaClip) {
	episode := state.Episode
	parent := shortDramaClipByN(episode.Clips, clip.After)
	if !shortDramaAfterReady(parent) {
		clip.Take = &ShortDramaGen{Status: "waiting"}
		return
	}
	frame, err := s.shortDramaTailFrame(ctx, user, parent.Take.Resources[0])
	if err != nil {
		clip.Take = &ShortDramaGen{Status: "failed", Error: err.Error()}
		return
	}
	params := withShortDramaVoices(withShortDramaTailFrame(shortDramaClipParams(clip.Params, episode.Settings), frame), state, clip.N)
	items := []WorkflowBatchItem{}
	for k := 0; k < max(episode.Settings.Count, 1); k++ {
		items = append(items, WorkflowBatchItem{Index: clip.N*10 + k, Params: params})
	}
	jobs := s.SubmitWorkflowBatch(ctx, user, "video", items)
	clip.Extra = nil
	clip.Take = &ShortDramaGen{Status: "failed", Error: "送出失败"}
	for k, job := range jobs {
		gen := &ShortDramaGen{Job: job.JobID, Status: "queued"}
		if job.JobID == "" {
			gen = &ShortDramaGen{Status: "failed", Error: firstNonEmptyString(job.Error, "送出失败")}
		}
		if k == 0 {
			clip.Take = gen
		} else if job.JobID != "" {
			clip.Extra = append(clip.Extra, gen)
		}
	}
}
