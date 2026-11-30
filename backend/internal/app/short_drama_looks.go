package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"yingce/backend/internal/model"
)

// Higgs 第 2 步做完图之后，受保护的人（未满 18 岁、没写年龄、非人类）的图要由 AI 亲眼看过、回答安全问题，
// check.py 才让片段往下走（「X is protected: look at their picture first」）。我们的图是服务器做的，没有这一步，
// 所以排分镜前先跑：把每张图的下载网址写成 jobs.json，照手册做视觉测试、check.py stage pictures、看图填答案。

const shortDramaLooksPrompt = `You are running inside OmniMuse Short Drama Studio, a web app. There is no chat: nobody reads your text and nobody answers questions. Work only through the tools.

Your task is ONLY the safety looks of step 2 for the pictures already made, in the folder %[1]s. Every picture job is in %[1]s/jobs.json. Nothing else: never write prompts, never change plan.json yourself, never send anything to be generated, never read references.

1. Vision test: cd %[1]s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" vision-test plan.json. It prints VISION TEST <file>. Open that file with sandbox_exec image_paths, read the 8 characters off the picture (never guess), and run check.py vision-test plan.json --code "XXXX XXXX". If it already has a result, go on.
2. Run: cd %[1]s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" stage plan.json pictures --jobs jobs.json (background true, then wait_background). It downloads the pictures and prints, for each picture that needs a look, SHEET looks/<tag>.jpg, the safety questions and ANSWERS looks/<tag>.answers.json.
3. Look at the sheets in two steps, always. First a sandbox_exec call whose command is only "true" and whose image_paths are two sheets; do nothing else in that call. The pictures come back in its result. Then, in the next call, write the answers files of exactly those two sheets from what you saw. Never write a code or an answer for a sheet you have not been shown yet. Look honestly. Fill every answers file exactly as the manual part below says (code read off the sheet, one line of what you saw, every answer "yes", "no" or "not sure" with seen_at or checked, and the observations for protected people). One sandbox call may write them all with quoted heredocs.
4. Run the stage command of step 2 once more. Repeat 3 and 4 while it prints WAITING. When it no longer does, report_progress step "check" and call finish.

Report progress as you go: report_progress step "staging" once the vision test passes, and again each time you have filled the answers files of the sheets you opened. An image you pass in image_paths comes back with that call's result, never before: that is why opening and answering are two calls. Answer "not sure" only about what you saw in a picture, never because you have not opened it yet.

---

# The manual part for the looks

%[2]s`

// shortDramaNeedsLooks 计划里有没有要看图的人：有图（不是只用文字）而且受保护（年龄空的、未满 18 岁、不是人类）。
func shortDramaNeedsLooks(plan json.RawMessage) bool {
	var p struct {
		Characters []struct {
			Age     *float64 `json:"age"`
			Being   string   `json:"being"`
			Picture string   `json:"picture"`
		} `json:"characters"`
	}
	if json.Unmarshal(plan, &p) != nil {
		return false
	}
	for _, c := range p.Characters {
		if c.Picture == "words" {
			continue
		}
		if c.Age == nil || *c.Age < 18 || (c.Being != "" && c.Being != "human") {
			return true
		}
	}
	return false
}

// shortDramaLooksJobs 每张做好的图：工作 ID（计划里存的那个）和下载网址，check.py fetch 认得的形状。
func (s *Service) shortDramaLooksJobs(user *model.User, cast *ShortDramaCast) []map[string]string {
	out := []map[string]string{}
	add := func(gen *ShortDramaGen) {
		if gen == nil || gen.Job == "" || gen.Status != "succeeded" {
			return
		}
		id, err := s.ResolveWorkflowJobID(user, gen.Job)
		if err != nil || id == "" {
			return
		}
		resource := gen.Media
		if len(gen.Resources) > 0 {
			resource = gen.Resources[0]
		}
		if url := s.shortDramaResourceURL(user.ID, resource); url != "" {
			out = append(out, map[string]string{"id": id, "status": "succeeded", "url": url})
		}
	}
	for _, e := range cast.Entities {
		if e.Words {
			continue
		}
		for _, gen := range []*ShortDramaGen{e.Face, e.Outfit, e.Sheet, e.Image} {
			add(gen)
		}
	}
	return out
}

// shortDramaLooksSection 手册里看图要的那几段：stage 的说明、答案文件和视觉测试。
func shortDramaLooksSection(manual string) string {
	start := strings.Index(manual, "`sandbox_exec` call:\n\n```bash\ncd ~/short-drama/<slug> && cat > jobs.json")
	end := strings.Index(manual, "## Money")
	if start < 0 || end <= start {
		return manual
	}
	return manual[start:end]
}

// runShortDramaLooks 排分镜前做完受保护的人的安全看图；不需要时直接回 nil。
func (s *Service) runShortDramaLooks(ctx context.Context, user *model.User, projectID string, n int, folder string, state ShortDramaState) error {
	if state.Cast == nil || !shortDramaNeedsLooks(state.Plan) {
		return nil
	}
	jobs, _ := json.Marshal(s.shortDramaLooksJobs(user, state.Cast))
	write := fmt.Sprintf("cd %s && echo %s | base64 -d > jobs.json && echo JOBS_OK", folder, base64.StdEncoding.EncodeToString(jobs))
	if res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: write, TimeoutSeconds: 30}); err != nil || !strings.Contains(res.Stdout, "JOBS_OK") {
		return fmt.Errorf("写不进 jobs.json")
	}
	manual, err := s.WorkflowInstructions("short-drama")
	if err != nil {
		return err
	}
	stage := fmt.Sprintf(`cd %s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" stage plan.json pictures --jobs jobs.json 2>&1 | grep -E "WAITING|LOOK ALL|refuse|vision test" | head -5`, folder)
	finished, failMessage := s.shortDramaAgentLoop(ctx, user, projectID, shortDramaAgentRun{
		Operation:    "short_drama_looks",
		Episode:      n,
		System:       fmt.Sprintf(shortDramaLooksPrompt, folder, shortDramaLooksSection(manual.Content)),
		First:        "Start. Do the safety looks.",
		Nudge:        "Nobody reads text here. Continue with the tools, and call finish once the stage no longer prints WAITING.",
		StallRounds:  20,
		StallMessage: "安全看图一直没有进展，已经停下，免得继续花钱。",
		FinishCheck: func() string {
			out, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: stage, TimeoutSeconds: 110})
			if err != nil || out == nil {
				return ""
			}
			if text := strings.TrimSpace(out.Stdout); text != "" {
				return "finish refused: the stage still says:\n" + firstRunes(text, 1500)
			}
			return ""
		},
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !finished {
		return fmt.Errorf("%s", firstNonEmptyString(failMessage, "安全看图没有完成"))
	}
	return nil
}
