package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// Short Drama Studio 的整集成片：Auto-edit（照说明书 auto-edit.md：剪接、人名卡、字幕）、
// 原片合成（Download Episode）和 Export ZIP。都在用户沙盒里跑说明书的脚本。

type ShortDramaFilm struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"` // original / edit
	Number    int       `json:"number,omitempty"`
	Kinds     []string  `json:"kinds,omitempty"`
	Model     string    `json:"model,omitempty"` // 剪这一版用的 agent 模型
	Resource  string    `json:"resource,omitempty"`
	URL       string    `json:"url,omitempty"` // 显示用，读项目时重新签名
	Seconds   float64   `json:"seconds,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type ShortDramaEdit struct {
	Status   string           `json:"status"` // idle / running / failed
	Task     string           `json:"task,omitempty"`
	Error    string           `json:"error,omitempty"`
	Kinds    []string         `json:"kinds,omitempty"`
	Films    []ShortDramaFilm `json:"films,omitempty"`
	Selected string           `json:"selected,omitempty"`
	Export   *ShortDramaFilm  `json:"export,omitempty"`
	// Notes 是合成整集时片段检查说的话（例如哪一段长度不对被拿掉），给用户看。
	Notes []string `json:"notes,omitempty"`
}

// shortDramaAssembleFilm 照手册「4. The film」合成整集：check.py film 检查每段的形状和长度，
// 再用它印出的 JOIN（assemble.py：统一 24 帧、每段音量拉平、限制爆音、硬切）在背景合成 episode.mp4。
func (s *Service) shortDramaAssembleFilm(ctx context.Context, user *model.User, folder string) ([]string, error) {
	check, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fmt.Sprintf(`cd %s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" film plan.json clips 2>&1`, shellPath(folder)), TimeoutSeconds: 110})
	if err != nil {
		return nil, err
	}
	notes := []string{}
	join := ""
	for _, line := range strings.Split(check.Stdout, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "TELL"):
			notes = append(notes, shortDramaTellNote(strings.TrimSpace(strings.TrimPrefix(line, "TELL"))))
		case strings.HasPrefix(line, "JOIN"):
			if i := strings.Index(line, ") "); i > 0 {
				join = strings.TrimSpace(line[i+2:])
			}
		}
	}
	if join == "" {
		return notes, fmt.Errorf("片段检查没通过：%s", firstRunes(strings.TrimSpace(check.Stdout), 400))
	}
	res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: join, Background: true})
	if err == nil {
		err = s.waitShortDramaBackground(ctx, user, res, 15*time.Minute)
	}
	return notes, err
}

// shortDramaEditDefaultModel 是自动剪辑默认用的模型（照 Higgs 流程后 Haiku 5.5 就够，其他步骤仍用 Sonnet 5.5）。
const shortDramaEditDefaultModel = "haiku-5.5"

var shortDramaEditKinds = map[string]bool{"montage": true, "screen_text": true, "subtitles": true, "music": true}

func (s *Service) updateShortDramaEdit(projectID, userID string, n int, change func(*ShortDramaState, *model.ShortDramaProject)) {
	lock := shortDramaChatLock(projectID)
	lock.Lock()
	defer lock.Unlock()
	item, err := s.repo.ShortDramaProject(userID, projectID)
	if err != nil || item == nil {
		return
	}
	full := readShortDramaState(item)
	state := episodeView(full, n)
	if state.Edit == nil {
		state.Edit = &ShortDramaEdit{Status: "idle"}
	}
	change(&state, item)
	putEpisodeView(&full, n, state)
	if err := s.saveShortDramaState(item, full); err != nil {
		slog.Warn("short drama edit save failed", "project", projectID, "error", err)
	}
}

type ShortDramaEditInput struct {
	Episode int      `json:"episode,omitempty"`
	Task    string   `json:"task"` // edit / original / export / select
	Kinds   []string `json:"kinds,omitempty"`
	Film    string   `json:"film,omitempty"`
	// Model 指定剪辑用的 agent 模型（模型名里含这段字，例如 deepseek、sonnet）；空的用默认。
	Model string `json:"model,omitempty"`
	// SubtitleLanguage 是字幕要用的语言（zh / en / ms）；空的是英文。
	SubtitleLanguage string `json:"subtitleLanguage,omitempty"`
}

// StartShortDramaEdit 开始剪辑、合成原片或打包导出。
func (s *Service) StartShortDramaEdit(ctx context.Context, user *model.User, id, baseURL string, input ShortDramaEditInput) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(user.ID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	n := max(input.Episode, 1)
	state := episodeView(readShortDramaState(item), n)
	if state.Episode == nil || len(state.Episode.Clips) == 0 {
		return ShortDramaProjectView{}, BadAuthRequest("还没有剧集")
	}
	if input.Task == "select" {
		s.updateShortDramaEdit(item.ID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) { state.Edit.Selected = input.Film })
		return s.ShortDramaProjectLive(ctx, user, item.ID)
	}
	for _, clip := range state.Episode.Clips {
		if clip.Take == nil || clip.Take.Status != "succeeded" || len(clip.Take.Resources) == 0 {
			return ShortDramaProjectView{}, BadAuthRequest(fmt.Sprintf("第 %d 段还没生成好", clip.N))
		}
	}
	if state.Edit != nil && state.Edit.Status == "running" {
		return ShortDramaProjectView{}, BadAuthRequest("上一个剪辑还在进行")
	}
	kinds := []string{}
	for _, kind := range input.Kinds {
		if shortDramaEditKinds[kind] {
			kinds = append(kinds, kind)
		}
	}
	if input.Task == "edit" && len(kinds) == 0 {
		return ShortDramaProjectView{}, BadAuthRequest("请至少选一种剪辑")
	}
	if input.Task != "edit" && input.Task != "original" && input.Task != "export" {
		return ShortDramaProjectView{}, BadAuthRequest("不认识的动作")
	}
	s.updateShortDramaEdit(item.ID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) {
		state.Edit.Status, state.Edit.Task, state.Edit.Error, state.Edit.Kinds = "running", input.Task, "", kinds
	})
	go func(user model.User) {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
		defer cancel()
		shortDramaRuns.Store(shortDramaRunKey(item.ID, n)+":edit", cancel)
		defer shortDramaRuns.Delete(shortDramaRunKey(item.ID, n) + ":edit")
		s.runShortDramaEdit(ctx, &user, item.ID, n, baseURL, input.Task, kinds, firstNonEmptyString(strings.TrimSpace(input.Model), shortDramaEditDefaultModel), shortDramaSubtitleLanguage(strings.TrimSpace(input.SubtitleLanguage)))
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			s.updateShortDramaEdit(item.ID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) {
				if state.Edit.Status == "running" {
					state.Edit.Status, state.Edit.Error = "failed", "剪辑卡住了，已停止，请重试"
				}
			})
		}
	}(*user)
	return s.ShortDramaProjectLive(ctx, user, item.ID)
}

// shortDramaPrepareTakes 把每段选用的版本下载进沙盒 clips/NN.mp4，写进 plan.json 的 take。
func (s *Service) shortDramaPrepareTakes(ctx context.Context, user *model.User, folder string, clips []ShortDramaClip) error {
	lines := []string{"set -e", "cd " + folder, "mkdir -p clips"}
	takes := map[string]string{}
	for _, clip := range clips {
		url := s.resourcePublicPath(user.ID, clip.Take.Resources[0])
		if url == "" {
			return fmt.Errorf("第 %d 段的影片读不到", clip.N)
		}
		name := fmt.Sprintf("%02d.mp4", clip.N)
		lines = append(lines, fmt.Sprintf("curl -sfL -A 'Mozilla/5.0 OmniMuseSandbox/1.0' -o clips/%s %s", name, shellQuote(url)))
		takes[fmt.Sprint(clip.N)] = name
	}
	raw, _ := json.Marshal(takes)
	lines = append(lines, "python3 - "+shellQuote(string(raw))+" <<'PY'\nimport json,sys\nt=json.loads(sys.argv[1])\np=json.load(open('plan.json'))\nfor c in p.get('clips') or []:\n    n=str(c.get('n'))\n    if n in t:\n        c['take']=t[n]\n        c.pop('skipped',None)\njson.dump(p,open('plan.json','w'),ensure_ascii=False,indent=1)\nprint('takes saved')\nPY")
	res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: strings.Join(lines, "\n"), Background: true})
	if err != nil {
		return err
	}
	return s.waitShortDramaBackground(ctx, user, res, 10*time.Minute)
}

func (s *Service) waitShortDramaBackground(ctx context.Context, user *model.User, res *SandboxExecResult, limit time.Duration) error {
	if res == nil || res.StatusPath == "" {
		if res != nil && res.ExitCode != nil && *res.ExitCode != 0 {
			return fmt.Errorf("沙盒命令失败：%s", firstRunes(res.Stderr, 300))
		}
		return nil
	}
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		time.Sleep(5 * time.Second)
		check, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: "printf 'STATUS:%s\\n' \"$(cat " + shellQuote(res.StatusPath) + " 2>/dev/null)\"; tail -c 1500 " + shellQuote(res.LogPath) + " 2>/dev/null", TimeoutSeconds: 30})
		if err != nil {
			continue
		}
		head, logText, _ := strings.Cut(check.Stdout, "\n")
		code := strings.TrimSpace(strings.TrimPrefix(head, "STATUS:"))
		if code == "" {
			continue
		}
		if code == "0" {
			return nil
		}
		return fmt.Errorf("沙盒命令失败（%s）：%s", code, firstRunes(strings.TrimSpace(logText), 400))
	}
	return fmt.Errorf("沙盒命令太久没完成")
}

// shortDramaUploadFile 把沙盒里的成品上传成用户的素材，回传素材 ID。
func (s *Service) shortDramaUploadFile(ctx context.Context, user *model.User, baseURL, file, filename, contentType string) (string, error) {
	ticket, err := s.CreateMediaUpload(user, baseURL, filename, contentType)
	if err != nil {
		return "", err
	}
	res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fmt.Sprintf("curl -sf -X PUT -H %s --upload-file %s %s", shellQuote("Content-Type: "+ticket.ContentType), shellQuote(file), shellQuote(ticket.UploadURL)), Background: true})
	if err != nil {
		return "", err
	}
	if err := s.waitShortDramaBackground(ctx, user, res, 10*time.Minute); err != nil {
		return "", err
	}
	results := s.ConfirmMediaUploads(user, []string{ticket.MediaID})
	if len(results) == 0 || results[0].Error != "" {
		message := "上传失败"
		if len(results) > 0 {
			message = results[0].Error
		}
		return "", fmt.Errorf("%s", message)
	}
	if resourceID, ok := s.MediaResourceID(user, ticket.MediaID); ok {
		return resourceID, nil
	}
	return ticket.MediaID, nil
}

func shortDramaEditPrompt(folder string, kinds []string, language string, introduced []string) string {
	known := ""
	if len(introduced) > 0 {
		known = "\nThese characters were already introduced in earlier episodes of this series: " + strings.Join(introduced, ", ") + ". Give them no name card in this episode; only a character new in this episode gets one.\n"
	}
	return fmt.Sprintf(`You are running inside OmniMuse Short Drama Studio, a web app. There is no chat: nobody reads your text and nobody answers questions. Work only through the tools.

The user pressed "Run auto-edit" with these kinds: %[2]s.

Already done for you, do not run them again: the plain film is joined (%[1]s/episode.mp4), the run folder %[1]s/edit is made by edit_input.py with exactly these kinds (fonts copied), and prepare.py has finished (run name: edit). Start at step 2 of the Auto-edit reference below.

Every command starts with:
cd %[1]s/edit && export DRAMA_SKILL_SCRIPTS="$HF_WORKFLOWS/short-drama/scripts/editor" DRAMA_ASR_LANGUAGE=%[3]s && S=$DRAMA_SKILL_SCRIPTS &&

Do these, in order, in as few tool calls as you can (batch shell steps into one command):
A. Read drama-work/excerpts/edit.txt and drama-work/cards/edit.md in one command, and look at every contact sheet page (drama-work/sheets/edit/pNN.jpg) with image_paths. For each name card, find the first close or medium shot where that character's face is clear and alone or in front: that is the card's moment, never a wide shot where they are small or behind someone.
B. With montage: read drama-work/joins/edit.md and look at its strips, two or more per call.
C. Write drama-work/edl/edit.py per the EDL reference. The studio's card design is fixed, do not design one: card_style = {"font": "Montserrat", "weight": 700} and nothing else; every name card dur=3, pos="low", align="right"; time captions pos="high" with their default look. Then in one command run it, edl_check.py and production.py validate. Fix and rerun until there are no errors; answer each warning in a note.
D. With subtitles: subtitles=True in the EDL, then python3 ../subs_from_plan.py drama-work/edl/edit.json (never subs.py). The subtitles are all of the script's lines in the language the user chose, timed by the voice: never edit, drop or retime them, even where the heard words differ. Run subs_from_plan.py again after every cut change. Always render after the last subs_from_plan.py run: the film must be rendered after the subtitles are made.
E. Render and QC in one background call (step 5 of the reference), then wait_background. Look at the QC pages; check each name card sits on that character's face. Fix and rerun only when something is wrong.
G. With music only, once the clean edit has passed QC: score it as the Auto-edit reference's "The score" and the music reference say: the beat list (timeline.py), one cue per scene, the concept and the prompts. Make every cue in ONE generate_music call (it replaces check.py music / price / sent / fetch and generate_audio_batch: never run those); each cue's seconds is its span plus 2, and its prompt writes that length ("23 seconds long"). Then music.py takes edit, the music parts in the EDL with music_asked="Add music", edl_check.py, production.py validate, and in one background call: python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" edited ../plan.json . && python3 $S/render.py drama-work/edl/edit.json --audio-only && python3 $S/qc_check.py edit --audio-only. Read the mix report; change a cue only where a measure shows a problem. Never generate a cue again unless its take is missing. When the score cannot be made (generate_music fails, or a cue comes back failed), do not try again: leave music out of the EDL, write web-result.json with the clean edit, and say in finish that the music was not made.
F. Run production.py validate: every asked kind must print done (music may be left out only when it could not be made). Then write %[1]s/web-result.json: {"plain": "%[1]s/episode.mp4", "edit": "<absolute path of the video validate prints: drama-work/out/edit/edit_music.mp4 with music, else drama-work/out/edit/edit_edit.mp4>", "seconds": <its length>} and call finish. finish is refused while an asked kind is not done.

Every background command: start it with background true, then call wait_background with its status_path and log_path; never poll. Skip uploads, showing and the report: the web app does them.`+known, folder, strings.Join(kinds, ", "), language)
}

// shortDramaEditReferences 是剪辑要用的说明书（Higgs 的 Auto-edit 和它指到的几份），一开始整份放进 system，缓存命中，不让 agent 一份份去读。
var shortDramaEditReferences = []string{"references/auto-edit.md", "references/editing.md", "references/edl.md", "references/pacing.md", "references/qc.md", "references/sound.md", "references/music.md"}

func (s *Service) shortDramaEditManual() (string, error) {
	var b strings.Builder
	for _, name := range shortDramaEditReferences {
		file, err := s.WorkflowBundleFile("short-drama", name, true)
		if err != nil {
			return "", err
		}
		b.WriteString("\n\n---\n\n# " + name + "\n\n" + file.Content)
	}
	return b.String(), nil
}

func (s *Service) runShortDramaEdit(ctx context.Context, user *model.User, projectID string, n int, baseURL, task string, kinds []string, prefer, subtitleLanguage string) {
	fail := func(message string) {
		s.updateShortDramaEdit(projectID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			state.Edit.Status, state.Edit.Error = "failed", message
		})
	}
	defer func() {
		if r := recover(); r != nil {
			slog.Error("short drama edit panic", "project", projectID, "panic", r)
			fail("出错了，请重试")
		}
	}()
	item, err := s.repo.ShortDramaProject(user.ID, projectID)
	if err != nil || item == nil {
		return
	}
	state := episodeView(readShortDramaState(item), n)
	folder := shortDramaEpisodeFolder(projectID, n)
	if err := s.ensureShortDramaFolder(ctx, user, item, n, state.Plan); err != nil {
		fail("沙盒里的项目文件不见了：" + err.Error())
		return
	}
	if err := s.shortDramaPrepareTakes(ctx, user, folder, state.Episode.Clips); err != nil {
		fail("下载片段失败：" + err.Error())
		return
	}
	switch task {
	case "original":
		notes, err := s.shortDramaAssembleFilm(ctx, user, folder)
		if err != nil {
			fail("合成整集失败：" + err.Error())
			return
		}
		resource, err := s.shortDramaUploadFile(ctx, user, baseURL, folder+"/episode.mp4", fmt.Sprintf("episode-%d.mp4", n), "video/mp4")
		if err != nil {
			fail("上传整集失败：" + err.Error())
			return
		}
		s.updateShortDramaEdit(projectID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			films := []ShortDramaFilm{}
			for _, film := range state.Edit.Films {
				if film.Kind != "original" {
					films = append(films, film)
				}
			}
			state.Edit.Films = append(films, ShortDramaFilm{ID: "original", Kind: "original", Resource: resource, CreatedAt: time.Now().UTC()})
			state.Edit.Status, state.Edit.Notes = "idle", notes
		})
	case "export":
		zip := fmt.Sprintf("cd %s && rm -f export.zip && zip -q -r export.zip clips $(ls episode.mp4 episode-original.mp4 2>/dev/null) $(python3 -c \"import json;r=json.load(open('web-result.json'));print(r.get('edit',''))\" 2>/dev/null) 2>/dev/null; ls -la export.zip", folder)
		res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: zip, Background: true})
		if err == nil {
			err = s.waitShortDramaBackground(ctx, user, res, 15*time.Minute)
		}
		if err != nil {
			fail("打包失败：" + err.Error())
			return
		}
		resource, err := s.shortDramaUploadFile(ctx, user, baseURL, folder+"/export.zip", "short-drama-export.zip", "application/zip")
		if err != nil {
			fail("上传压缩档失败：" + err.Error())
			return
		}
		s.updateShortDramaEdit(projectID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			state.Edit.Export = &ShortDramaFilm{ID: "export", Kind: "export", Resource: resource, CreatedAt: time.Now().UTC()}
			state.Edit.Status = "idle"
		})
	default:
		// 每次剪辑从头来：上一次的工作文件夹和结果改名留着，不给这一次沿用。
		fresh := fmt.Sprintf("cd %s && stamp=$(date +%%s) && if [ -d edit ]; then mv edit edit-old-$stamp; fi && if [ -f web-result.json ]; then mv web-result.json web-result-old-$stamp.json; fi", folder)
		if _, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: fresh, TimeoutSeconds: 30}); err != nil {
			fail("沙盒出错：" + err.Error())
			return
		}
		manual, err := s.shortDramaEditManual()
		if err != nil {
			fail("读不到剪辑说明书")
			return
		}
		language := strings.TrimSpace(item.Language)
		if language == "" {
			language = "auto"
		}
		kindSet := map[string]bool{}
		for _, kind := range kinds {
			kindSet[kind] = true
		}
		skipASR := ""
		if !kindSet["montage"] && !kindSet["subtitles"] {
			skipASR = " --skip-asr"
		}
		notes, err := s.shortDramaAssembleFilm(ctx, user, folder)
		if err != nil {
			fail("合成整集失败：" + err.Error())
			return
		}
		s.updateShortDramaEdit(projectID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) { state.Edit.Notes = notes })
		setup := fmt.Sprintf(`cd %[1]s && python3 "$HF_WORKFLOWS/short-drama/scripts/edit_input.py" plan.json clips --kinds %[2]s --out edit && mkdir -p edit/drama-work/fonts && cp "$HF_WORKFLOWS"/short-drama/scripts/editor/fonts/*.ttf edit/drama-work/fonts/ && cd edit && export DRAMA_SKILL_SCRIPTS="$HF_WORKFLOWS/short-drama/scripts/editor" DRAMA_ASR_LANGUAGE=%[3]s && python3 "$DRAMA_SKILL_SCRIPTS/prepare.py" .%[4]s`, folder, strings.Join(kinds, ","), shellQuote(language), skipASR)
		res, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: setup, Background: true})
		if err == nil {
			err = s.waitShortDramaBackground(ctx, user, res, 8*time.Minute)
		}
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			fail("准备剪辑素材失败：" + err.Error())
			return
		}
		if kindSet["subtitles"] {
			plan, err := s.ReadSandboxFile(ctx, user, folder+"/plan.json", 4<<20)
			if err != nil {
				plan = state.Plan
			}
			if err := s.prepareShortDramaSubtitles(ctx, user, folder, plan, subtitleLanguage); err != nil {
				fail("准备字幕失败：" + err.Error())
				return
			}
		}
		introduced := shortDramaIntroducedCharacters(readShortDramaState(item), n)
		finished, failMessage := s.shortDramaAgentLoop(ctx, user, projectID, shortDramaAgentRun{
			Operation: "short_drama_edit",
			Episode:   n,
			System:    shortDramaEditPrompt(folder, kinds, language, introduced) + manual,
			First:     "Start at step A.",
			Nudge:     "Nobody reads text here. Continue with the tools, and call finish once web-result.json is written.",
			Prefer:    prefer,
			FinishCheck: func() string {
				extra := shortDramaEditFinishExtra(kindSet["subtitles"], introduced)
				check := fmt.Sprintf(`cd %s/edit && export DRAMA_SKILL_SCRIPTS="$HF_WORKFLOWS/short-drama/scripts/editor" && python3 "$DRAMA_SKILL_SCRIPTS/production.py" validate production.json drama-work/edl/edit.json 2>&1 | tail -20; python3 -c 'import json;e=json.load(open("drama-work/edl/edit.json"));bad=[c.get("name") for c in e.get("cards",[]) if c.get("type")=="name" and (c.get("dur")!=3 or c.get("pos")!="low" or c.get("align")!="right")];s=e.get("card_style") or {};print("CARDS_OK" if not e.get("cards") or (s=={"font":"Montserrat","weight":700} and not bad) else "card design failed: card_style must be exactly {\"font\": \"Montserrat\", \"weight\": 700} and name cards dur=3 pos=low align=right, then render again")'; test -s ../web-result.json && echo RESULT_OK; %s`, folder, extra)
				out, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: check, TimeoutSeconds: 60})
				if err != nil {
					return ""
				}
				// 照手册：配乐做不成就回报，不一直重试；其他种类一定要完成。
				text := strings.NewReplacer(`{"kind": "music", "status": "failed"}`, `{"kind": "music", "status": "not made"}`, `{"kind":"music","status":"failed"}`, `{"kind":"music","status":"not made"}`).Replace(out.Stdout + out.Stderr)
				if strings.Contains(strings.ToLower(text), "failed") || !strings.Contains(text, "RESULT_OK") || !strings.Contains(text, "CARDS_OK") || !strings.Contains(text, "EXTRA_OK") {
					return "finish refused: every asked kind must be done and web-result.json written. production.py validate says:\n" + firstRunes(text, 1500)
				}
				return ""
			},
		})
		if ctx.Err() != nil {
			return
		}
		if !finished {
			fail(firstNonEmptyString(failMessage, "剪辑没有在限定步数内完成，请重试"))
			return
		}
		raw, err := s.ReadSandboxFile(ctx, user, folder+"/web-result.json", 1<<20)
		var result struct {
			Plain   string  `json:"plain"`
			Edit    string  `json:"edit"`
			Seconds float64 `json:"seconds"`
		}
		if err != nil || json.Unmarshal(raw, &result) != nil || result.Edit == "" {
			fail("读不到剪辑结果")
			return
		}
		editResource, err := s.shortDramaUploadFile(ctx, user, baseURL, result.Edit, fmt.Sprintf("episode-%d-edit.mp4", n), "video/mp4")
		if err != nil {
			fail("上传剪辑版失败：" + err.Error())
			return
		}
		// 有配乐时照手册交两个版本：无配乐的剪辑版和配乐版。
		cleanResource := ""
		if containsString(kinds, "music") && strings.HasSuffix(result.Edit, "_music.mp4") {
			cleanResource, _ = s.shortDramaUploadFile(ctx, user, baseURL, strings.TrimSuffix(result.Edit, "_music.mp4")+"_edit.mp4", fmt.Sprintf("episode-%d-edit-no-music.mp4", n), "video/mp4")
		}
		plainResource := ""
		if result.Plain != "" {
			plainResource, _ = s.shortDramaUploadFile(ctx, user, baseURL, result.Plain, fmt.Sprintf("episode-%d.mp4", n), "video/mp4")
		}
		// 要了配乐却没做成：这一版不算有配乐，告诉用户可以再试。
		madeKinds := kinds
		musicMissing := containsString(kinds, "music") && !strings.HasSuffix(result.Edit, "_music.mp4")
		if musicMissing {
			madeKinds = []string{}
			for _, kind := range kinds {
				if kind != "music" {
					madeKinds = append(madeKinds, kind)
				}
			}
		}
		usedModel := ""
		if value, ok := shortDramaUsedModels.Load(shortDramaRunKey(projectID, n) + ":short_drama_edit"); ok {
			usedModel, _ = value.(string)
		}
		s.updateShortDramaEdit(projectID, user.ID, n, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			number := 1
			for _, film := range state.Edit.Films {
				if film.Kind == "edit" && film.Number >= number {
					number = film.Number + 1
				}
			}
			films := state.Edit.Films
			if plainResource != "" {
				kept := []ShortDramaFilm{}
				for _, film := range films {
					if film.Kind != "original" {
						kept = append(kept, film)
					}
				}
				films = append(kept, ShortDramaFilm{ID: "original", Kind: "original", Resource: plainResource, CreatedAt: time.Now().UTC()})
			}
			id := fmt.Sprintf("edit-%d", number)
			if cleanResource != "" {
				clean := []string{}
				for _, kind := range kinds {
					if kind != "music" {
						clean = append(clean, kind)
					}
				}
				films = append(films, ShortDramaFilm{ID: id + "-clean", Kind: "edit", Number: number, Kinds: clean, Model: usedModel, Resource: cleanResource, Seconds: result.Seconds, CreatedAt: time.Now().UTC()})
			}
			films = append(films, ShortDramaFilm{ID: id, Kind: "edit", Number: number, Kinds: madeKinds, Model: usedModel, Resource: editResource, Seconds: result.Seconds, CreatedAt: time.Now().UTC()})
			state.Edit.Films, state.Edit.Selected, state.Edit.Status = films, id, "idle"
			if musicMissing {
				state.Edit.Notes = append(state.Edit.Notes, "这次配乐没做成，剪接、字卡和字幕都好了。要配乐的话，再按一次自动剪辑并勾配乐。")
			}
		})
	}
}

// StopShortDramaWork 停掉这个项目在后台跑的 agent（排分镜、剪辑）。
func (s *Service) StopShortDramaWork(userID, id string) (ShortDramaProjectView, error) {
	item, err := s.repo.ShortDramaProject(userID, strings.TrimSpace(id))
	if err != nil {
		return ShortDramaProjectView{}, err
	}
	if item == nil {
		return ShortDramaProjectView{}, NotFound("项目不存在")
	}
	full := readShortDramaState(item)
	changed := false
	for _, n := range shortDramaEpisodeNumbers(full) {
		for _, key := range []string{shortDramaRunKey(item.ID, n), shortDramaRunKey(item.ID, n) + ":edit"} {
			if cancel, ok := shortDramaRuns.Load(key); ok {
				cancel.(context.CancelFunc)()
			}
		}
		state := episodeView(full, n)
		if state.Edit != nil && state.Edit.Status == "running" {
			state.Edit.Status, state.Edit.Error = "failed", "已停止"
			changed = true
		}
		if state.Episode != nil && state.Episode.Status == "planning" {
			state.Episode.Status, state.Episode.Error = "failed", "已停止"
			changed = true
		}
		putEpisodeView(&full, n, state)
	}
	// 第 2 集起的分析停了也要标出来，画面才不会一直显示分析中。
	for _, slot := range full.More {
		if slot != nil && slot.Analysis != nil && slot.Analysis.Status == "running" {
			now := time.Now().UTC()
			slot.Analysis.Status, slot.Analysis.Error, slot.Analysis.FinishedAt = "failed", "已停止", &now
			changed = true
		}
	}
	if changed {
		if err := s.saveShortDramaState(item, full); err != nil {
			return ShortDramaProjectView{}, err
		}
	}
	return shortDramaView(item), nil
}

var shortDramaNoLookTell = regexp.MustCompile(`^I couldn't look at the clips with (.+) myself \(clips? ([^)]*)\); please check them$`)

// shortDramaTellNote 本站不做 AI 安全看图，check.py 会说哪几段有受保护的人（未成年）没被看过：改成给用户看的中文。
func shortDramaTellNote(tell string) string {
	m := shortDramaNoLookTell.FindStringSubmatch(tell)
	if m == nil {
		return tell
	}
	names := strings.ReplaceAll(m[1], " and ", "、")
	clips := strings.ReplaceAll(strings.ReplaceAll(m[2], " ", ""), ",", "、")
	return "第 " + clips + " 段有未成年角色（" + names + "），AI 没有检查过画面，请自己看一下。"
}
