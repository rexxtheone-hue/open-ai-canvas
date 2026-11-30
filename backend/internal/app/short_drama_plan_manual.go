package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"yingce/backend/internal/model"
)

// 分析剧本照 Higgs 的做法：固定的事（存剧本、剧集设定）服务器先做；AI 只拿「做计划」这一步要的几段说明，
// 一段一段写进 plan.json（plan-put），最后 check.py plan 要印 OK 才算完成。

// markdownSection 取出 heading 那一节（到下一个同级或更高级的标题，或 stop 开头的那一行为止）。
func markdownSection(text, heading, stop string) string {
	level := len(heading) - len(strings.TrimLeft(heading, "#"))
	var out []string
	on := false
	for _, line := range strings.Split(text, "\n") {
		if !on {
			if trimmed := strings.TrimSpace(line); trimmed == heading || (level == 0 && strings.HasPrefix(trimmed, heading)) {
				on = true
				out = append(out, line)
			}
			continue
		}
		if stop != "" && strings.HasPrefix(line, stop) {
			break
		}
		if trimmed := strings.TrimLeft(line, "#"); trimmed != line && strings.HasPrefix(trimmed, " ") && len(line)-len(trimmed) <= level {
			break
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// shortDramaPlanManual 是做计划要的说明：谁能出现在剧里、「1. The plan」、script.md、角色资料、分段大纲；
// 第 2 集起再加上「More episodes」和整份 pictures.md（要写新角色的画面描述）。
func (s *Service) shortDramaPlanManual(laterEpisode bool) (string, error) {
	skill, err := s.WorkflowInstructions("short-drama")
	if err != nil {
		return "", err
	}
	read := func(name string) (string, error) {
		file, err := s.WorkflowBundleFile("short-drama", name, true)
		if err != nil {
			return "", err
		}
		return file.Content, nil
	}
	script, err := read("references/script.md")
	if err != nil {
		return "", err
	}
	pictures, err := read("references/pictures.md")
	if err != nil {
		return "", err
	}
	clips, err := read("references/clips.md")
	if err != nil {
		return "", err
	}
	parts := []string{
		markdownSection(skill.Content, "## Who can be in it", ""),
		markdownSection(skill.Content, "## 1. The plan (stop 1)", "**Price.**"),
		script,
		markdownSection(clips, "## 1. From scenes to clips", ""),
	}
	if laterEpisode {
		parts = append(parts, markdownSection(skill.Content, "**More episodes.**", "## "), pictures)
	} else {
		parts = append(parts, markdownSection(pictures, "## 1. Cast read", ""), markdownSection(pictures, "## 2. Line-up check", ""))
	}
	for i, part := range parts {
		if strings.TrimSpace(part) == "" {
			return "", fmt.Errorf("说明书少了第 %d 段", i+1)
		}
	}
	return "\n\n---\n\n# The parts of the Short Drama manual this step needs\n\n" + strings.Join(parts, "\n\n---\n\n"), nil
}

func shortDramaPlanPromptV2(item *model.ShortDramaProject, folder, saved string) string {
	return fmt.Sprintf(`You are running inside OmniMuse Short Drama Studio, a web app. There is no chat: nobody reads your text and nobody answers questions. Work only through the tools. This studio allows up to 10 character pictures in one episode, not 8: the manual's "at most 8 character pictures" reads as 10 here, and check.py keeps 10.

The user already made every choice on the web page:
- Title: %[1]q (keep it unless the script states its own title).
- Look: style_id %[2]q, style %[3]q. Aspect ratio %[4]s. Quality "480p". Edit kinds ["montage", "screen_text", "subtitles"].
- Mode: full auto, episode 1 only.

Already done for you, do not redo it: the folder %[5]s exists; the user's script is saved there as script.user.txt and script.full.txt by check.py script-save, which printed:
%[6]s
The series overview (teaser, genre, tone) is done too.

Your task is ONLY the plan, in these stages, as the manual parts below define. Everything you need is below: do not read other references. Write each stage as its own part file and save it with check.py plan-put (quoted heredocs, one sandbox call per stage where it fits):
1. split: write script.txt (this episode's own lines, word for word from script.user.txt, a blank line between lines: each spoken line keeps its speaker label as the author wrote it, "阿杰：（轻声）Pak Hamid……" or "MAYA: I said I didn't know.", and each action line stands alone; leave out title pages, cast lists, time codes and notes). In scenes[], every spoken line is kind dialogue, narration or thought with its who and delivery, never action: a line under a narrator label (旁白, 画外音, NARRATOR, V.O.) is narration, and when a character narrates, that label goes in their labels. Then part 1: title, aspect_ratio, quality, edit_kinds, style_id, style, look, episode_lines, narrator_voice, user_answers [], not_people, and characters (names, aliases, labels, ages with the script's quote or null, being, picture, voice card), locations and props. report_progress "split".
2. scenes: every scene with its staging and lines, as the scenes[] entry says. report_progress "scenes".
2b. polish (the doctor pass, script.md section 3; the user asked for it on the web page): only where the viewer is told of an event of a scene and never sees it, add the action that shows it, at most one a scene, inside that scene's staging (never in script.txt, which stays word for word). Dialogue, names, ages, facts and places never change. When nothing needs it, change nothing. Save with plan-put.
3. staging: states, left_out, the hook. report_progress "staging".
4. catalog: the clips outline (n, scene, seconds, covers; the hook in clip 1). report_progress "catalog".
5. check: cd %[5]s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" plan plan.json --script script.txt. Fix every problem it prints with plan-put and run it again until it prints OK. report_progress "check", then call finish. finish is refused until check.py plan prints OK.

Unclear ages stay null (protected); never invent an age. Do NOT: run the vision test, quote prices, write plan_shown, write picture prompts, or generate anything. Write notes %[7]s.`,
		item.Title, item.Style, shortDramaStyleKind(item.Style), item.AspectRatio, folder, strings.TrimSpace(saved), shortDramaNoteLanguage(item))
}

// shortDramaPlanFinishCheck 只有 check.py plan 印 OK 才让 agent 结束。
func (s *Service) shortDramaPlanFinishCheck(ctx context.Context, user *model.User, folder string, pictures bool) func() string {
	return func() string {
		// 整份输出都要看：OK 印在第一行，后面可能接上百行 LEFT OUT 和 WARN，只看尾巴会看不到。
		// 先印服务器自己的台词检查（LINES: 开头），再印 check.py 的结果。
		command := fmt.Sprintf(`cd %s && (echo %s | base64 -d | python3 - plan.json || true) && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" plan plan.json --script script.txt > .plan-check.txt 2>&1; grep -qx OK .plan-check.txt && echo OK || tail -30 .plan-check.txt`, shellPath(folder), base64.StdEncoding.EncodeToString([]byte(shortDramaLinesCheck)))
		if pictures {
			command += fmt.Sprintf(` ; echo PICTURES; cd %s && python3 "$HF_WORKFLOWS/short-drama/scripts/check.py" pictures plan.json 2>&1 | tail -20`, shellPath(folder))
		}
		out, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: command, TimeoutSeconds: 110})
		if err != nil || out == nil {
			return ""
		}
		planPart, _, _ := strings.Cut(out.Stdout, "PICTURES")
		if strings.Contains(planPart, "LINES: ") {
			return "finish refused: these lines are not split right (fix them in plan.json with plan-put):\n" + firstRunes(planPart, 2500)
		}
		for _, line := range strings.Split(planPart, "\n") {
			if strings.TrimSpace(line) == "OK" {
				return ""
			}
		}
		return "finish refused: check.py plan does not print OK yet. It says:\n" + firstRunes(out.Stdout, 2500)
	}
}

// shortDramaOverviewFromScript 一次模型调用写剧集设定（Higgs 的 series bible）。
func (s *Service) shortDramaOverviewFromScript(ctx context.Context, user *model.User, script, language string) (ShortDramaOverview, error) {
	channel, channelModel, err := s.shortDramaPreferredModel("haiku-5.5")
	if err != nil {
		channel, channelModel, err = s.shortDramaAgentModel()
	}
	if err != nil {
		return ShortDramaOverview{}, err
	}
	config, err := s.resolveProviderConfig(providerConfig{ChannelID: channel.ID, ChannelModelKey: channelModel.ModelKey})
	if err != nil {
		return ShortDramaOverview{}, err
	}
	if len(script) > 60000 {
		script = script[:60000]
	}
	callCtx := context.WithValue(ctx, providerAnalyticsKey{}, providerAnalyticsContext{
		Service: s, Billing: s.taskBilling(), UserID: user.ID, ChannelID: channel.ID, Capability: "text",
		Operation: "short_drama_analysis", Model: channelModel.ModelKey, ProxyURL: channel.ProxyURL,
	})
	callCtx = withProtocolRegistry(callCtx, s.protocolRegistry())
	system := `Read the screenplay and answer with one JSON object only, no other text: {"teaser": "two sentences for a viewer, no spoilers of the ending", "genre": "...", "tone": "...", "tropes": ["...", "..."], "setting": "...", "time_period": "..."}. Write every value ` + language + `. genre, tone, setting and time_period are a few words each; tropes are 2 to 4 short genre tropes.`
	stream := true
	canonical := &canonicalAgentRequest{Messages: []map[string]interface{}{{"role": "user", "content": script}}, ToolChoice: "auto", SystemPrompt: system, Effort: shortDramaEffort}
	result, err := runAgentToolTask(callCtx, canvasGenerationInput{Mode: "text", Config: config, Metadata: map[string]interface{}{}, AgentRequests: &agentToolRequests{Canonical: canonical}, TextOptions: canvasTextOptions{Stream: &stream, MaxOutputTokens: 1000}})
	if err != nil {
		return ShortDramaOverview{}, err
	}
	text, _ := result["text"].(string)
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return ShortDramaOverview{}, fmt.Errorf("剧集设定不是 JSON")
	}
	var out struct {
		Teaser     string   `json:"teaser"`
		Genre      string   `json:"genre"`
		Tone       string   `json:"tone"`
		Tropes     []string `json:"tropes"`
		Setting    string   `json:"setting"`
		TimePeriod string   `json:"time_period"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil || strings.TrimSpace(out.Teaser) == "" {
		return ShortDramaOverview{}, fmt.Errorf("剧集设定读不懂")
	}
	return ShortDramaOverview{Teaser: strings.TrimSpace(out.Teaser), Genre: out.Genre, Tone: out.Tone, Tropes: out.Tropes, Setting: out.Setting, TimePeriod: out.TimePeriod}, nil
}

// shortDramaLinesCheck 是服务器自己的台词检查（不靠 check.py）：客户的剧本什么写法都有，
// 说出口的台词被存成 action 就永远不会被念出来，没写 who 的台词也一样。有问题就印 LINES: 开头的行。
const shortDramaLinesCheck = `import json, re, sys
p = json.load(open(sys.argv[1]))
names = {"旁白", "画外音", "独白", "narrator", "narration", "v.o.", "vo"}
for c in p.get("characters") or []:
    for n in [c.get("id"), c.get("name")] + list(c.get("aliases") or []) + list(c.get("labels") or []):
        if n:
            names.add(re.sub(r"\(.*?\)|（.*?）", "", str(n)).strip().lower())
label = re.compile(r"^\s*([^:：（()）\n]{1,20}?)\s*(?:\([^)]*\)|（[^）]*）)?\s*[:：]\s*(.+)$", re.S)
bad = []
for s in p.get("scenes") or []:
    for ln in s.get("lines") or []:
        t = (ln.get("text") or "").strip()
        where = "%s line %s" % (s.get("id"), ln.get("n"))
        if ln.get("kind") == "action":
            m = label.match(t)
            if m and m.group(1).strip().lower() in names:
                bad.append("%s is spoken by %s but saved as an action, so nobody would say it: give it kind dialogue (or narration), its who and delivery: %s" % (where, m.group(1).strip(), t[:80]))
        elif not ln.get("who"):
            bad.append("%s is spoken but has no who: name the character who says it: %s" % (where, t[:80]))
for b in bad[:30]:
    print("LINES: " + b)
`
