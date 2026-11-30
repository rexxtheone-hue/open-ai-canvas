package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"yingce/backend/internal/model"
)

// 字幕照剧本：每段讲哪几句、在第几秒，排片段时就写在 plan.json 的 clips[].audio 里。
// 字幕的字直接用这些台词（不是目标语言的先翻好），Whisper 只拿来把开始和结束对准真的声音。

var shortDramaSubtitleLanguages = map[string]string{"zh": "Simplified Chinese", "en": "English", "ms": "Malay (Bahasa Melayu)"}

// shortDramaSubtitleLanguage 是用户选的字幕语言，没选就是英文。
func shortDramaSubtitleLanguage(code string) string {
	if _, ok := shortDramaSubtitleLanguages[code]; ok {
		return code
	}
	return "en"
}

// shortDramaPlanLines 是 plan.json 里每句要讲出来的台词，key 是「段:第几句」。
func shortDramaPlanLines(plan json.RawMessage) ([]string, map[string]string) {
	var p struct {
		Clips []struct {
			N     int `json:"n"`
			Audio []struct {
				Text string `json:"text"`
			} `json:"audio"`
		} `json:"clips"`
	}
	keys, lines := []string{}, map[string]string{}
	if json.Unmarshal(plan, &p) != nil {
		return keys, lines
	}
	for _, clip := range p.Clips {
		for i, line := range clip.Audio {
			text := strings.TrimSpace(line.Text)
			if text == "" {
				continue
			}
			key := fmt.Sprintf("%d:%d", clip.N, i)
			keys = append(keys, key)
			lines[key] = text
		}
	}
	return keys, lines
}

// translateShortDramaLines 把不是目标语言的台词翻成目标语言（一次 Haiku 调用）；已经是目标语言的照原样。
func (s *Service) translateShortDramaLines(ctx context.Context, user *model.User, lines map[string]string, target string) (map[string]string, error) {
	if len(lines) == 0 {
		return lines, nil
	}
	language := shortDramaSubtitleLanguages[target]
	system := `You write film subtitles. The user sends a JSON object of spoken lines from one short drama episode. Answer with one JSON object only, no other text, with the same keys: each value is that line as a subtitle in ` + language + `. A line already fully in ` + language + ` stays exactly as written. Any other line, or any words in it from another language, is translated so the whole subtitle reads naturally in ` + language + `, keeping the meaning, the tone and the punctuation style of a subtitle. Names of people and places stay as they are; a food or place word that viewers of ` + language + ` know by its local name (for example sambal, nasi lemak) may stay. Keep each subtitle about as short as the line.`
	return s.translateShortDramaTexts(ctx, user, lines, system)
}

// translateShortDramaTexts 一次 Haiku 调用：送一个 JSON 物件，收回同样 key 的 JSON；没翻到的照原文。
func (s *Service) translateShortDramaTexts(ctx context.Context, user *model.User, texts map[string]string, system string) (map[string]string, error) {
	raw, _ := json.Marshal(texts)
	text, err := s.shortDramaHaikuText(ctx, user, "short_drama_edit", system, string(raw))
	if err != nil {
		return nil, err
	}
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("翻译不是 JSON")
	}
	out := map[string]string{}
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil {
		return nil, fmt.Errorf("翻译读不懂")
	}
	for key, value := range texts {
		if strings.TrimSpace(out[key]) == "" {
			out[key] = value
		}
	}
	return out, nil
}

// shortDramaHaikuText 用 Haiku（没有就用预设模型）回一段文字，给翻译、读年龄这类小工作。
func (s *Service) shortDramaHaikuText(ctx context.Context, user *model.User, operation, system, input string) (string, error) {
	channel, channelModel, err := s.shortDramaPreferredModel("haiku-5.5")
	if err != nil {
		channel, channelModel, err = s.shortDramaAgentModel()
	}
	if err != nil {
		return "", err
	}
	config, err := s.resolveProviderConfig(providerConfig{ChannelID: channel.ID, ChannelModelKey: channelModel.ModelKey})
	if err != nil {
		return "", err
	}
	callCtx := context.WithValue(ctx, providerAnalyticsKey{}, providerAnalyticsContext{
		Service: s, Billing: s.taskBilling(), UserID: user.ID, ChannelID: channel.ID, Capability: "text",
		Operation: operation, Model: channelModel.ModelKey, ProxyURL: channel.ProxyURL,
	})
	callCtx = withProtocolRegistry(callCtx, s.protocolRegistry())
	stream := true
	canonical := &canonicalAgentRequest{Messages: []map[string]interface{}{{"role": "user", "content": input}}, ToolChoice: "auto", SystemPrompt: system, Effort: shortDramaEffort}
	result, err := runAgentToolTask(callCtx, canvasGenerationInput{Mode: "text", Config: config, Metadata: map[string]interface{}{}, AgentRequests: &agentToolRequests{Canonical: canonical}, TextOptions: canvasTextOptions{Stream: &stream, MaxOutputTokens: 4000}})
	if err != nil {
		return "", err
	}
	text, _ := result["text"].(string)
	return text, nil
}

// shortDramaIntroducedCharacters 是第 n 集之前各集已经出现过的角色名字（这些人第 n 集不再打名字字卡）。
func shortDramaIntroducedCharacters(state ShortDramaState, n int) []string {
	if n <= 1 {
		return nil
	}
	plans := []json.RawMessage{state.Plan}
	for _, slot := range state.More {
		if slot != nil && slot.Number < n {
			plans = append(plans, slot.Plan)
		}
	}
	names := []string{}
	for _, raw := range plans {
		var p struct {
			Characters []map[string]any `json:"characters"`
		}
		if json.Unmarshal(raw, &p) != nil {
			continue
		}
		for _, c := range p.Characters {
			if name := strings.TrimSpace(planString(c["name"])); name != "" && !containsString(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// shortDramaEditFinishExtra 是剪辑结束前多检查的两件事：字幕是照剧本做的、前几集出现过的角色没有名字字卡。印 EXTRA_OK 才算过。
func shortDramaEditFinishExtra(subtitles bool, introduced []string) string {
	lower := []string{}
	for _, name := range introduced {
		lower = append(lower, strings.ToLower(name))
	}
	names, _ := json.Marshal(lower)
	check := "False"
	if subtitles {
		check = "True"
	}
	script := `import json,os,sys,subprocess
ok=True
if ` + check + `:
    out=subprocess.run(['python3','../subs_from_plan.py','drama-work/edl/edit.json','--check'],capture_output=True,text=True)
    if 'SUBS_OK' not in out.stdout:
        print((out.stdout+out.stderr).strip()[-400:] or 'subtitles failed: run python3 ../subs_from_plan.py drama-work/edl/edit.json, then render again'); ok=False
    else:
        film='drama-work/out/edit/edit_edit.mp4'
        if not os.path.exists(film) or os.path.getmtime(film) < os.path.getmtime('drama-work/subtitles/edit.json'):
            print('subtitles failed: the film was rendered before these subtitles were made, so it does not carry them: render again (step E), then redo the music mix if music was asked'); ok=False
names=json.loads(sys.argv[1])
e=json.load(open('drama-work/edl/edit.json'))
bad=[c.get('name') for c in e.get('cards') or [] if c.get('type')=='name' and str(c.get('name') or '').strip().lower() in names]
if bad:
    print('name cards failed: %s were introduced in earlier episodes: remove their name cards, then render again' % ', '.join(map(str,bad))); ok=False
print('EXTRA_OK' if ok else '')`
	return "python3 -c " + shellQuote(script) + " " + shellQuote(string(names))
}

// prepareShortDramaSubtitles 在剪辑开始前写好 subs.lines.json（目标语言的每句台词）和 subs_from_plan.py。
func (s *Service) prepareShortDramaSubtitles(ctx context.Context, user *model.User, folder string, plan json.RawMessage, target string) error {
	_, lines := shortDramaPlanLines(plan)
	translated, err := s.translateShortDramaLines(ctx, user, lines, target)
	if err != nil {
		translated = lines
	}
	raw, _ := json.Marshal(map[string]any{"lang": target, "lines": translated})
	if err := s.writeSandboxText(ctx, user, folder+"/subs.lines.json", string(raw)); err != nil {
		return err
	}
	return s.writeSandboxText(ctx, user, folder+"/subs_from_plan.py", shortDramaPlanSubsScript)
}

// shortDramaPlanSubsScript 在 subs.py 之后跑（在 edit/ 里）：照 plan.json 的台词和时间重写 drama-work/subtitles/edit.json。
const shortDramaPlanSubsScript = `"""Subtitles from the plan: every spoken line of plan.json clips[].audio, in the chosen language (../subs.lines.json).
Each line is timed by the voice: the script's letters of the clip are matched in order to the letters Whisper heard
(drama-work/transcripts/<run>/<clip>.json), a line runs from its first matched letter to its last; a line Whisper missed
keeps its planned window, moved by how late or early the clip's other lines came. Then the clip's seconds go onto the cut.
Run from the edit folder after every cut change: python3 ../subs_from_plan.py drama-work/edl/edit.json
With --check it writes nothing and says whether drama-work/subtitles/<run>.json holds exactly these subtitles."""
import difflib, json, os, re, statistics, sys, unicodedata
sys.path.insert(0, os.environ["DRAMA_SKILL_SCRIPTS"])
import dramaenv as E
import subs as SB
import timeline as R

edl = json.load(open(sys.argv[1]))
run = edl["run"]
plan = json.load(open("../plan.json"))
chosen = json.load(open("../subs.lines.json"))
texts = chosen.get("lines") or {}
cjk = chosen.get("lang") == "zh"
segs, total_f = R.resolve_timeline(edl)
fps = R.FPS
total = total_f / fps
path = E.path("subtitles", run + ".json")
checking = "--check" in sys.argv[2:]
built = json.load(open(path)) if os.path.exists(path) else {"run": run, "events": []}


def letters(text):
    """the letters a line is said with: lower-case letters, digits and CJK characters, nothing else"""
    return [ch for ch in unicodedata.normalize("NFKC", text).lower() if ch.isalnum()]


ASR = {}


def heard_words(clip):
    """the clip's words as Whisper hears them, timed in the clip's own seconds: our own pass over the clip file
    (word timestamps), cached in drama-work/plan_asr/<clip>.json. Mostly-Chinese lines are heard as Chinese; it listens
    with and without voice detection and keeps the pass that matches more of the script's letters."""
    cid = "c%d" % clip.get("n")
    if cid in ASR:
        return ASR[cid]
    cache = E.path("plan_asr", cid + ".json")
    if os.path.exists(cache):
        ASR[cid] = json.load(open(cache))
        return ASR[cid]
    src = next((c.get("src") or c.get("draft") for c in E.clips(run) if c.get("id") == cid), None)
    said = [ch for line in clip.get("audio") or [] for ch in letters(line.get("text") or "")]
    language = "zh" if said and sum(ord(ch) > 0x2E80 for ch in said) > 0.3 * len(said) else None
    best = []
    if src and os.path.exists(src):
        from faster_whisper import WhisperModel
        model = ASR.get("_model") or WhisperModel("small", compute_type="int8")
        ASR["_model"] = model
        def matched(words):
            heard = [ch for w in words for ch in letters(w["w"])]
            return sum(size for _, _, size in difflib.SequenceMatcher(None, said, heard, autojunk=False).get_matching_blocks())
        for vad in (True, False):
            segments, _ = model.transcribe(src, language=language, word_timestamps=True, vad_filter=vad, condition_on_previous_text=False)
            words = [{"w": w.word, "s": float(w.start), "e": float(w.end)} for seg in segments for w in (seg.words or [])]
            if matched(words) > matched(best):
                best = words
    os.makedirs(os.path.dirname(cache), exist_ok=True)
    json.dump(best, open(cache, "w"), ensure_ascii=False)
    ASR[cid] = best
    return best


def heard_letters(clip):
    out = []
    for w in heard_words(clip):
        chars = letters(w.get("w") or "")
        s, e = float(w.get("s", 0)), float(w.get("e", 0))
        for k, ch in enumerate(chars):
            out.append((ch, s + (e - s) * k / max(len(chars), 1), s + (e - s) * (k + 1) / max(len(chars), 1)))
    return out


def rate_of(chars):
    """letters a second a line is said at: CJK about 4, other scripts about 13"""
    return 4.0 if any(ord(ch) > 0x2E80 for ch in chars) else 13.0


def timed_lines(clip):
    """[(line index, start, end)] in the clip's own seconds. A line runs from the voice of its first letter to its
    last; where Whisper heard only part of it, the missing head or tail is reckoned from its letter count; a line
    Whisper missed sits between its neighbours, in its planned length."""
    lines = clip.get("audio") or []
    said, owner, pos = [], [], []
    for i, line in enumerate(lines):
        chars = letters(line.get("text") or "")
        said += chars
        owner += [i] * len(chars)
        pos += list(range(len(chars)))
    heard = heard_letters(clip)
    got = {}
    if said and heard:
        sm = difflib.SequenceMatcher(None, said, [h[0] for h in heard], autojunk=False)
        for a, b, size in sm.get_matching_blocks():
            for k in range(size):
                got.setdefault(owner[a + k], []).append((pos[a + k],) + heard[b + k][1:])
    anchored = {}
    for i, line in enumerate(lines):
        chars = letters(line.get("text") or "")
        hits = sorted(got.get(i) or [], key=lambda h: h[1])
        need = max(2, len(chars) // 6)
        if len(hits) < need:
            continue
        groups, cur = [], [hits[0]]
        for h in hits[1:]:
            if h[1] - cur[-1][2] > 1.2:
                groups.append(cur)
                cur = []
            cur.append(h)
        groups.append(cur)
        best = max(groups, key=len)
        if len(best) < need:
            continue
        rate = rate_of(chars)
        first, last = min(best, key=lambda h: h[0]), max(best, key=lambda h: h[0])
        start = first[1] - first[0] / rate
        end = last[2] + min(0.6, (len(chars) - 1 - last[0]) / rate)
        anchored[i] = (max(0.0, start), end)
    shifts = [anchored[k][0] - float(lines[k]["from"]) for k in anchored if lines[k].get("from") is not None]
    shift = statistics.median(shifts) if shifts else 0.0
    out = []
    for i, line in enumerate(lines):
        if line.get("from") is None or line.get("to") is None:
            continue
        chars = letters(line.get("text") or "")
        if i in anchored:
            a, b = anchored[i]
        else:
            a, b = float(line["from"]) + shift, float(line["to"]) + shift
            before = [anchored[k] for k in anchored if k < i]
            after = [anchored[k] for k in anchored if k > i]
            if before:
                a = max(a, max(e for _, e in before) + 0.1)
            if after:
                b = min(b, min(s for s, _ in after) - 0.1)
        b = max(b, a + 1.0)
        out.append((i, a, b))
    # 开头对到真的出声：往前 1.5 秒内、上一句讲完之后的第一个字（Whisper 听错了字，出声的时间还是对的）
    words = sorted(heard_words(clip), key=lambda w: w["s"])
    for k, (i, a, b) in enumerate(out):
        floor = out[k - 1][2] - 0.05 if k else 0.0
        voiced = [w["s"] for w in words if a - 1.5 <= w["s"] <= a + 0.3 and w["s"] >= floor]
        if voiced:
            out[k] = (i, min(voiced), b)
    return out


def to_cut(clip, t):
    """a clip second -> the cut's second, or None where the cut leaves it out"""
    f = t * fps
    for s in segs:
        if s.get("clip") != clip or s.get("src") is None:
            continue
        if s["fin"] <= f < s["fout"]:
            return (s["t0f"] + (f - s["fin"]) / s.get("speed", 1.0)) / fps
    return None


def window(clip, a, b):
    kept = [x for x in (to_cut(clip, a + (b - a) * k / 20) for k in range(21)) if x is not None]
    return (min(kept), max(kept)) if kept else None


def units(text):
    """a CJK character or a whole Latin word (with what sticks to it) at a time, never cut inside a word"""
    return re.findall(r"[A-Za-z0-9À-ɏ'’\-]+[^\sA-Za-z0-9À-ɏ]*|\S", text)


def width(u):
    return sum(0.55 if ch.isascii() else 1.0 for ch in u)


def pieces(text):
    """one subtitle's text cut into readable pieces: CJK about 16 wide, ending on punctuation where it can; others by
    sentence while two wrapped lines cannot hold it"""
    if cjk:
        parts, cur, w = [], "", 0.0
        for u in units(text):
            sep = " " if cur and (u[0].isascii() and u[0].isalnum() or cur[-1].isascii() and cur[-1] not in " ") else ""
            if cur and w + width(u) > 16:
                parts.append(cur)
                cur, w, sep = "", 0.0, ""
            cur += sep + u
            w += width(u)
            if u[-1] in "，。？！；：,.?!" and w >= 10:
                parts.append(cur)
                cur, w = "", 0.0
        if cur.strip():
            parts.append(cur)
        return [p.strip() for p in parts if p.strip()]
    if len(text) <= 2 * SB.MAXC:
        return [text]
    out, cur = [], ""
    for sentence in re.split(r"(?<=[.?!])\s+", text):
        if cur and len(cur) + 1 + len(sentence) > 2 * SB.MAXC:
            out.append(cur)
            cur = sentence
        else:
            cur = (cur + " " + sentence).strip()
    if cur:
        out.append(cur)
    return out


events = []
for clip in plan.get("clips") or []:
    cid = "c%d" % clip.get("n")
    audio = clip.get("audio") or []
    for i, a, b in timed_lines(clip):
        line = audio[i]
        text = (texts.get("%d:%d" % (clip.get("n"), i)) or line.get("text") or "").strip()
        span = window(cid, a, b) if text else None
        if not span:
            continue
        start, end = span
        end = max(end, start + 1.0)
        parts = pieces(text)
        weight = sum(width(p) for p in parts) or 1
        t = start
        for p in parts:
            d = (end - start) * width(p) / weight
            events.append({"start": round(t, 3), "end": round(t + d, 3), "text": p, "who": line.get("who"),
                           "lines": [p] if cjk else SB.wrap(p)})
            t += d

events.sort(key=lambda e: e["start"])
for a, b in zip(events, events[1:]):
    if a["end"] > b["start"] - 0.07:
        a["end"] = max(a["start"] + 0.3, b["start"] - 0.07)
events = [e for e in events if e["start"] < total and e["end"] - e["start"] >= 0.3]
for k, e in enumerate(events, 1):
    e["end"] = min(e["end"], total)
    e["i"] = k
if checking:
    have = [e.get("text") for e in built.get("events") or []]
    want = [e["text"] for e in events]
    if built.get("source") == "plan" and built.get("cut") == SB.cut_key(segs) and have == want:
        print("SUBS_OK")
    else:
        print("subtitles failed: the burned subtitles are not all the script lines of this cut (%d of %d): run python3 ../subs_from_plan.py drama-work/edl/edit.json, never edit its json, then render again" % (len([t for t in have if t in want]), len(want)))
    sys.exit(0)
built["run"] = run
built["cut"] = SB.cut_key(segs)
built["events"] = events
built["source"] = "plan"
json.dump(built, open(path, "w"), ensure_ascii=False, indent=1)
SB.write_srt(events, path[:-5] + ".srt")
print("PLAN_SUBS %d lines (%s)" % (len(events), chosen.get("lang")))
`
