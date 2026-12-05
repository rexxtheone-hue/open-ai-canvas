package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/model"
)

// 延续接段（手册 clips.md 第 8 节）：同一场、同一个地方、没有时间跳跃的下一段，是上一段的「往前延续」。
// 上一段生成完、文件检查通过后，把它的 job id 存进 plan.json，跑 check.py clips --link N 写出这一段的请求再送出。
// 还在等上一段的片段，Take 的状态是 "waiting"。

var shortDramaLinkBusy sync.Map

func shortDramaClipByN(clips []ShortDramaClip, n int) *ShortDramaClip {
	for i := range clips {
		if clips[i].N == n {
			return &clips[i]
		}
	}
	return nil
}

// shortDramaParentReady 是上一段生成好、文件检查也没问题。
func shortDramaParentReady(parent *ShortDramaClip) bool {
	return parent != nil && parent.Take != nil && parent.Take.Status == "succeeded" && parent.Take.Check == "" && parent.Take.Job != ""
}

// shortDramaLinkRequest 在沙盒里写出第 clip.N 段（延续上一段）的请求参数。
func (s *Service) shortDramaLinkRequest(ctx context.Context, user *model.User, folder string, clip, parent *ShortDramaClip) (map[string]any, error) {
	jobID, err := s.ResolveWorkflowJobID(user, parent.Take.Job)
	if err != nil || jobID == "" {
		return nil, fmt.Errorf("读不到第 %d 段的 job id", parent.N)
	}
	setJobs := fmt.Sprintf(`import json
p=json.load(open('plan.json'))
for c in p.get('clips') or []:
    if c.get('n')==%d: c['job']=%q
    if c.get('n')==%d: c.pop('job',None)
json.dump(p,open('plan.json','w'),ensure_ascii=False,indent=1)
print('jobs set')`, parent.N, jobID, clip.N)
	command := fmt.Sprintf("cd %s && python3 - <<'PY'\n%s\nPY\npython3 \"$HF_WORKFLOWS/short-drama/scripts/check.py\" clips plan.json --batch 12 --image-role image_references --video-role video_references --link %d 2>&1 | tail -15; ls -t args/.held/clip-%d*.json args/clip-%d*.json 2>/dev/null | grep -v -E '\\.(sent|slots|quote|price|meta)\\.json$' | head -1",
		shellPath(folder), setJobs, clip.N, clip.N, clip.N)
	out, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: command, TimeoutSeconds: 110})
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(out.Stdout), "\n")
	file := strings.TrimSpace(lines[len(lines)-1])
	if !strings.HasSuffix(file, ".json") || !strings.Contains(file, fmt.Sprintf("clip-%d", clip.N)) {
		return nil, fmt.Errorf("写不出第 %d 段的请求：%s", clip.N, firstRunes(out.Stdout, 300))
	}
	raw, err := s.ReadSandboxFile(ctx, user, folder+"/"+file, 2<<20)
	if err != nil {
		return nil, err
	}
	var request struct {
		Requests []WorkflowBatchItem `json:"requests"`
	}
	if json.Unmarshal(raw, &request) != nil || len(request.Requests) == 0 || request.Requests[0].Params == nil {
		return nil, fmt.Errorf("第 %d 段的请求读不懂", clip.N)
	}
	params := request.Requests[0].Params
	delete(params, "get_cost")
	return params, nil
}

// shortDramaWaitingReady 是在等上一段的片段，而上一段已经好了（延续或接尾帧）。
func shortDramaWaitingReady(clips []ShortDramaClip, clip ShortDramaClip) bool {
	if clip.Take == nil || clip.Take.Status != "waiting" {
		return false
	}
	if clip.Extends > 0 {
		return shortDramaParentReady(shortDramaClipByN(clips, clip.Extends))
	}
	return clip.After > 0 && shortDramaAfterReady(shortDramaClipByN(clips, clip.After))
}

// submitShortDramaLink 送出延续的那一段；上一段还没好就标成 waiting。
func (s *Service) submitShortDramaLink(ctx context.Context, user *model.User, folder string, state ShortDramaState, clip *ShortDramaClip) {
	episode := state.Episode
	parent := shortDramaClipByN(episode.Clips, clip.Extends)
	if !shortDramaParentReady(parent) {
		clip.Take = &ShortDramaGen{Status: "waiting"}
		return
	}
	params, err := s.shortDramaLinkRequest(ctx, user, folder, clip, parent)
	if err != nil {
		clip.Take = &ShortDramaGen{Status: "failed", Error: err.Error()}
		return
	}
	clip.Params = params
	jobs := s.SubmitWorkflowBatch(ctx, user, "video", []WorkflowBatchItem{{Index: clip.N * 10, Params: withShortDramaVoices(shortDramaClipParams(params, episode.Settings), state, clip.N)}})
	if len(jobs) == 0 || jobs[0].JobID == "" {
		message := "送出失败"
		if len(jobs) > 0 && jobs[0].Error != "" {
			message = jobs[0].Error
		}
		clip.Take = &ShortDramaGen{Status: "failed", Error: message}
		return
	}
	clip.Take = &ShortDramaGen{Job: jobs[0].JobID, Status: "queued"}
}

// releaseShortDramaLinks 读项目时：等上一段的片段，上一段好了就在背景送出（每个项目同一时间只送一次）。
func (s *Service) releaseShortDramaLinks(user *model.User, item *model.ShortDramaProject) {
	full := readShortDramaState(item)
	for _, n := range shortDramaEpisodeNumbers(full) {
		view := episodeView(full, n)
		if view.Episode == nil {
			continue
		}
		ready := false
		for _, clip := range view.Episode.Clips {
			if shortDramaWaitingReady(view.Episode.Clips, clip) {
				ready = true
			}
		}
		if !ready {
			continue
		}
		key := shortDramaRunKey(item.ID, n) + ":links"
		if _, busy := shortDramaLinkBusy.LoadOrStore(key, true); busy {
			continue
		}
		go func(n int, user model.User, projectID string) {
			defer shortDramaLinkBusy.Delete(key)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			folder := shortDramaEpisodeFolder(projectID, n)
			current, err := s.repo.ShortDramaProject(user.ID, projectID)
			if err != nil || current == nil {
				return
			}
			snapshot := episodeView(readShortDramaState(current), n)
			if snapshot.Episode == nil {
				return
			}
			sent := map[int]*ShortDramaClip{}
			for i := range snapshot.Episode.Clips {
				clip := &snapshot.Episode.Clips[i]
				if !shortDramaWaitingReady(snapshot.Episode.Clips, *clip) {
					continue
				}
				if clip.Extends > 0 {
					s.submitShortDramaLink(ctx, &user, folder, snapshot, clip)
				} else {
					s.submitShortDramaAfter(ctx, &user, snapshot, clip)
				}
				sent[clip.N] = clip
			}
			if len(sent) == 0 {
				return
			}
			s.updateShortDramaEpisode(projectID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) {
				for i := range state.Episode.Clips {
					if done, ok := sent[state.Episode.Clips[i].N]; ok && state.Episode.Clips[i].Take != nil && state.Episode.Clips[i].Take.Status == "waiting" {
						state.Episode.Clips[i].Take, state.Episode.Clips[i].Params, state.Episode.Clips[i].Extra = done.Take, done.Params, done.Extra
					}
				}
			})
			slog.Info("short drama links sent", "project", projectID, "episode", n, "count", len(sent))
		}(n, *user, item.ID)
	}
}

// 延续接段只送上一段的最后几秒当参考影片：参考影片的秒数也计费，接画面只要看结尾的站位、光线和动作。
const videoExtensionTailSeconds = 4

var videoExtensionTails sync.Map

// videoExtensionTail 把参考影片剪成最后 4 秒存成新素材；原片不长于 5 秒就照用原片。
func (s *Service) videoExtensionTail(ctx context.Context, user *model.User, resourceID string) (string, error) {
	key := user.ID + ":" + resourceID
	if cached, ok := videoExtensionTails.Load(key); ok {
		return cached.(string), nil
	}
	stream, err := s.OpenResourceRange(user.ID, resourceID, "")
	if err != nil {
		return "", err
	}
	defer stream.Body.Close()
	source := stream.Resource
	if source.DurationMs > 0 && source.DurationMs <= (videoExtensionTailSeconds+1)*1000 {
		return resourceID, nil
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return "", fmt.Errorf("剪接段参考影片需要 ffmpeg")
	}
	dir, err := os.MkdirTemp("", "drama-tail-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "in.mp4"), filepath.Join(dir, "tail.mp4")
	file, err := os.Create(in)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(file, stream.Body)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	cutCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cutCtx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-sseof", fmt.Sprintf("-%d", videoExtensionTailSeconds), "-i", in,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", out)
	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("剪不出上一段的结尾：%s", firstRunes(strings.TrimSpace(string(output)), 300))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return "", err
	}
	size := int64(len(data))
	day, err := s.reserveUserUploadQuota(user.ID, size)
	if err != nil {
		return "", err
	}
	tail, stored, err := s.storeResource(user.ID, "video", fmt.Sprintf("tail-%s.mp4", resourceID), "video/mp4", size, source.Width, source.Height, videoExtensionTailSeconds*1000, bytes.NewReader(data), nil, false)
	if err != nil || !stored {
		s.releaseUserUploadQuota(user.ID, day, size)
	} else {
		s.commitUserUploadQuota(user.ID, size)
	}
	if err != nil {
		return "", err
	}
	videoExtensionTails.Store(key, tail.ID)
	return tail.ID, nil
}
