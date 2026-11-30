package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/model"
)

// 剧本跨几十年时，同一个人有好几个年龄。check.py 只认得英文写法的年龄（「LEO (8)」），中文、马来文剧本的年龄会被清空，
// 所以由这里读剧本：每个角色几岁（写进脸的 prompt）、同一个人不同年龄的先后（下一个年龄用上一个选好的脸当参考），
// 以及道具或场景里出现谁的脸（例如旧照片，要等那些人的脸选好再做）。

const shortDramaAgeFaceModel = "nano_banana_2_1"

var shortDramaAgesReading sync.Map

type shortDramaPlanPerson struct {
	ID       string
	Name     string
	Look     string
	SameAs   string
	Prompt   string
	IsPerson bool
}

func shortDramaPlanPeople(state ShortDramaState) []shortDramaPlanPerson {
	plans := []json.RawMessage{state.Plan}
	for _, slot := range state.More {
		if slot != nil {
			plans = append(plans, slot.Plan)
		}
	}
	out := []shortDramaPlanPerson{}
	seen := map[string]bool{}
	for _, raw := range plans {
		var p struct {
			Characters []map[string]any `json:"characters"`
			Locations  []map[string]any `json:"locations"`
			Props      []map[string]any `json:"props"`
		}
		if len(raw) == 0 || json.Unmarshal(raw, &p) != nil {
			continue
		}
		for _, c := range p.Characters {
			id := planString(c["id"])
			if id == "" || seen["c:"+id] {
				continue
			}
			seen["c:"+id] = true
			out = append(out, shortDramaPlanPerson{ID: id, Name: planString(c["name"]), Look: planString(c["look"]), SameAs: planString(c["younger_self_of"]), IsPerson: true})
		}
		for _, group := range [][]map[string]any{p.Props, p.Locations} {
			for _, l := range group {
				id := planString(l["id"])
				if id == "" || seen["t:"+id] {
					continue
				}
				seen["t:"+id] = true
				out = append(out, shortDramaPlanPerson{ID: id, Name: planString(l["name"]), Look: planString(l["look"]), Prompt: firstRunes(planString(l["prompt"]), 400)})
			}
		}
	}
	return out
}

const shortDramaAgesSystem = `You read a short drama script and its cast list, and answer with one JSON object only, no other text.

For each character id: the age the script states for that exact person, or for that age of them (one person can be cast several times at different ages; the script may say "8 岁的阿杰", "阿杰（38岁）", "60 多岁", "晚年约 75 岁", "umur 10 tahun" or "LEO (8)"). Write it as a short English phrase that goes right before the person's noun in a picture prompt: "8-year-old", "38-year-old", "sixty-something", "75-year-old" (write "75-year-old" for "about 75"). Also give years as a number (60 for sixty-something). Use only ages the script states; null for both when it states none.

For each character id that is the same person as another character id at a different age or time (the boy and the man he grows into, the old woman and her younger self): the id of that person's main card, the one for the age the story mostly shows (usually the present-day one). Leave the main card itself out, and leave out people who are only one card.

For each prop and location id: the character ids whose faces can be seen in it (a photo, a portrait, a poster showing them). Use the id of the person at the age they have in that picture (a photo of the boy at 8 names the 8-year-old's id). An empty list otherwise.

Answer: {"characters": {"<id>": {"age": "8-year-old", "years": 8}}, "same_person": {"<id>": "<main card id>"}, "depicts": {"<id>": ["<character id>"]}}`

type shortDramaAgesAnswer struct {
	Characters map[string]struct {
		Age   *string  `json:"age"`
		Years *float64 `json:"years"`
	} `json:"characters"`
	SamePerson map[string]string   `json:"same_person"`
	Depicts    map[string][]string `json:"depicts"`
}

func (s *Service) readShortDramaAges(ctx context.Context, user *model.User, script string, people []shortDramaPlanPerson) (shortDramaAgesAnswer, error) {
	cast := map[string]any{}
	chars, things := []map[string]string{}, []map[string]string{}
	for _, p := range people {
		if p.IsPerson {
			chars = append(chars, map[string]string{"id": p.ID, "name": p.Name, "look": p.Look, "same_person_as": p.SameAs})
		} else {
			things = append(things, map[string]string{"id": p.ID, "name": p.Name, "look": firstNonEmptyString(p.Look, p.Prompt)})
		}
	}
	cast["characters"], cast["props_and_locations"] = chars, things
	castJSON, _ := json.Marshal(cast)
	text, err := s.shortDramaHaikuText(ctx, user, "short_drama_pictures", shortDramaAgesSystem, "SCRIPT:\n"+script+"\n\nCAST:\n"+string(castJSON))
	if err != nil {
		return shortDramaAgesAnswer{}, err
	}
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return shortDramaAgesAnswer{}, fmt.Errorf("年龄不是 JSON")
	}
	var answer shortDramaAgesAnswer
	if err := json.Unmarshal([]byte(text[start:end+1]), &answer); err != nil {
		return shortDramaAgesAnswer{}, fmt.Errorf("年龄读不懂")
	}
	return answer, nil
}

// applyShortDramaAges 写进角色的年龄、同一个人的先后（AgeOf 指向上一个年龄）和道具上出现的人。
func applyShortDramaAges(entities []ShortDramaCastEntity, people []shortDramaPlanPerson, answer shortDramaAgesAnswer) {
	years := map[string]float64{}
	index := map[string]int{}
	for i := range entities {
		e := &entities[i]
		index[e.Kind+":"+e.ID] = i
		if e.Kind != "character" {
			e.Depicts = nil
			for _, id := range answer.Depicts[e.ID] {
				if id = strings.TrimSpace(id); id != "" && !containsString(e.Depicts, id) {
					e.Depicts = append(e.Depicts, id)
				}
			}
			continue
		}
		e.Age, e.AgeOf = "", ""
		if a, ok := answer.Characters[e.ID]; ok {
			if a.Age != nil {
				e.Age = strings.TrimSpace(*a.Age)
			}
			if a.Years != nil {
				years[e.ID] = *a.Years
			}
		}
	}
	// 计划里没写 younger_self_of（手册没有这个字段，模型不一定写）就用读年龄时回答的同一个人。
	root := map[string]string{}
	for _, p := range people {
		same := p.SameAs
		if same == "" {
			same = strings.TrimSpace(answer.SamePerson[p.ID])
		}
		if p.IsPerson && same != "" && same != p.ID {
			root[p.ID] = same
		}
	}
	family := map[string][]string{}
	for id, r := range root {
		for steps := 0; root[r] != "" && root[r] != id && steps < 10; steps++ {
			r = root[r]
		}
		if _, ok := index["character:"+r]; ok {
			family[r] = append(family[r], id)
		}
	}
	for r, members := range family {
		for _, id := range members {
			if i, ok := index["character:"+id]; ok {
				entities[i].AgeOf = r
			}
		}
		base, known := years[r]
		if !known {
			continue
		}
		// 往年轻和往老各排一串，由近到远，每个接着上一个：38 → 18 → 15 → 8；60 多 → 75。
		younger, older := []string{}, []string{}
		for _, id := range members {
			if y, ok := years[id]; ok && y < base {
				younger = append(younger, id)
			} else if ok && y > base {
				older = append(older, id)
			}
		}
		for _, chain := range [][]string{younger, older} {
			sort.SliceStable(chain, func(a, b int) bool { return abs64(years[chain[a]]-base) < abs64(years[chain[b]]-base) })
			prev := r
			for _, id := range chain {
				entities[index["character:"+id]].AgeOf = prev
				prev = id
			}
		}
	}
}

func abs64(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// ensureShortDramaAges 角色名单变了（新项目、加了一集）就在背景读一次年龄。
func (s *Service) ensureShortDramaAges(user *model.User, item *model.ShortDramaProject) {
	state := readShortDramaState(item)
	if state.Cast == nil || state.Cast.Status != "ready" || state.Cast.AgesFor == len(state.Cast.Entities) {
		return
	}
	if _, busy := shortDramaAgesReading.LoadOrStore(item.ID, true); busy {
		return
	}
	go func(user model.User, projectID string) {
		defer shortDramaAgesReading.Delete(projectID)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		current, err := s.repo.ShortDramaProject(user.ID, projectID)
		if err != nil || current == nil {
			return
		}
		state := readShortDramaState(current)
		script := current.ScriptText
		for _, slot := range state.More {
			if slot != nil && slot.Script != "" && !strings.Contains(script, slot.Script) {
				script += "\n\n" + slot.Script
			}
		}
		people := shortDramaPlanPeople(state)
		answer, err := s.readShortDramaAges(ctx, &user, script, people)
		if err != nil {
			slog.Warn("short drama ages failed", "project", projectID, "error", err)
			return
		}
		s.updateShortDramaCast(projectID, user.ID, func(state *ShortDramaState, _ *model.ShortDramaProject) {
			applyShortDramaAges(state.Cast.Entities, people, answer)
			state.Cast.AgesFor = len(state.Cast.Entities)
		})
	}(*user, item.ID)
}

var shortDramaFaceOpening = regexp.MustCompile(`(?i)\b(face close up of )(an?) `)

// 计划没写年龄时 prompt 会写「person of unclear age」；年龄读到了就拿掉，免得和插进去的年龄矛盾。
var shortDramaUnclearAge = regexp.MustCompile(`(?i) of (an )?unclear age`)

// shortDramaFaceWithAge 把年龄放进脸的 prompt（「face close up of an 8-year-old Chinese Malaysian boy」）。
func shortDramaFaceWithAge(prompt, age string) string {
	age = strings.TrimSpace(age)
	if age == "" || prompt == "" || strings.Contains(strings.ToLower(prompt), strings.ToLower(age)) {
		return prompt
	}
	prompt = shortDramaUnclearAge.ReplaceAllString(prompt, "")
	article := "a"
	lower := strings.ToLower(age)
	if strings.ContainsRune("aeiou8", rune(lower[0])) || strings.HasPrefix(lower, "11-") || strings.HasPrefix(lower, "18-") {
		article = "an"
	}
	if loc := shortDramaFaceOpening.FindStringSubmatchIndex(prompt); loc != nil {
		return prompt[:loc[3]] + article + " " + age + " " + prompt[loc[5]+1:]
	}
	return prompt + " The person is " + article + " " + age + " person."
}

func shortDramaEntityAt(entities []ShortDramaCastEntity, kind, id string) *ShortDramaCastEntity {
	for i := range entities {
		if entities[i].Kind == kind && entities[i].ID == id {
			return &entities[i]
		}
	}
	return nil
}

// shortDramaFaceRequest 是这个角色的脸要怎么做：一般用 Midjourney 出 4 张；同一个人的另一个年龄，等上一个年龄的脸选好，
// 用那张脸当参考做一张 2×2 四宫格（Midjourney 不能放参考图），做好裁成 4 张给用户挑。还在等的话回传等谁。
func shortDramaFaceRequest(entities []ShortDramaCastEntity, entity *ShortDramaCastEntity) (map[string]any, bool, string) {
	prompt := shortDramaFaceWithAge(castPromptOf(entity, "face"), entity.Age)
	if entity.AgeOf == "" {
		return map[string]any{"model": shortDramaFaceModel, "prompt": prompt, "aspect_ratio": "3:4"}, false, ""
	}
	prev := shortDramaEntityAt(entities, "character", entity.AgeOf)
	if prev == nil {
		return map[string]any{"model": shortDramaFaceModel, "prompt": prompt, "aspect_ratio": "3:4"}, false, ""
	}
	if prev.Face == nil || prev.Face.Media == "" {
		return nil, false, prev.Name
	}
	age := firstNonEmptyString(entity.Age, "different-age")
	text := "A 2x2 grid of four separate portraits of the same person, four equal panels in two rows and two columns divided by thin plain white gutters, no text and no labels. Each panel follows the description below; the four differ only slightly in expression, head angle and light, like four takes of one photo shoot.\n\nThe attached reference image shows this person " + shortDramaAgeWas(prev.Age) + ". Keep only who they are from it: the bone structure, the shape of the brows, eyes, nose and lips, the skin tone and origin, so family would know them at once. Everything that age changes must change: show this person " + shortDramaAgeNow(age, prev.Age) + ". " + shortDramaAgeChanges(entity.Age, prev.Age) + " The result must not look like a copy of the reference photo; someone comparing the two should see at a glance that years have passed.\n\nEach panel: " + prompt
	return map[string]any{
		"model": shortDramaAgeFaceModel, "prompt": text, "aspect_ratio": "3:4", "resolution": "2k",
		"medias": []any{map[string]any{"role": "image_references", "value": prev.Face.Media}},
	}, true, ""
}

// shortDramaDepictedRefs 道具或场景里出现的人：每个人选好的脸当参考；有人还没选好就回传等谁。
func shortDramaDepictedRefs(entities []ShortDramaCastEntity, entity *ShortDramaCastEntity) ([]any, string, string) {
	if len(entity.Depicts) == 0 {
		return nil, "", ""
	}
	medias := []any{}
	names := []string{}
	for _, id := range entity.Depicts {
		person := shortDramaEntityAt(entities, "character", id)
		if person == nil || person.Words || person.Drawn {
			continue
		}
		if person.Face == nil || person.Face.Media == "" {
			return nil, "", person.Name
		}
		medias = append(medias, map[string]any{"role": "image_references", "value": person.Face.Media})
		names = append(names, fmt.Sprintf("attached reference image %d is %s's face", len(names)+1, strings.TrimSpace(person.Age+" "+person.Name)))
	}
	if len(medias) == 0 {
		return nil, "", ""
	}
	return medias, "The people in this picture must have the faces of the attached reference images: " + strings.Join(names, "; ") + ". Match each face exactly, at the age shown.\n\n", ""
}

// shortDramaCropGrid 把四宫格裁成 4 张（左上、右上、左下、右下），存成用户的图片素材。
func (s *Service) shortDramaCropGrid(ctx context.Context, user *model.User, resourceID string) ([]string, error) {
	url := s.resourcePublicPath(user.ID, resourceID)
	if url == "" {
		return nil, fmt.Errorf("四宫格读不到")
	}
	dir := "~/short-drama/grids"
	command := fmt.Sprintf(`mkdir -p %[1]s && cd %[1]s && curl -sfL -A 'Mozilla/5.0 OmniMuseSandbox/1.0' -o %[2]s.src %[3]s && IM=$(command -v magick || command -v convert) && $IM %[2]s.src -crop 2x2@ +repage -shave 1.5%%x1.5%% +repage -quality 92 %[2]s-%%d.jpg && rm -f %[2]s.src && ls %[2]s-0.jpg %[2]s-1.jpg %[2]s-2.jpg %[2]s-3.jpg >/dev/null && echo GRID_OK`,
		shellPath(dir), resourceID, shellQuote(url))
	out, err := s.SandboxExec(ctx, user, SandboxExecInput{Command: command, TimeoutSeconds: 110})
	if err != nil {
		return nil, err
	}
	if !strings.Contains(out.Stdout, "GRID_OK") {
		return nil, fmt.Errorf("四宫格裁不开：%s", firstRunes(out.Stderr+out.Stdout, 200))
	}
	ids := []string{}
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("%s-%d.jpg", resourceID, i)
		data, err := s.ReadSandboxFile(ctx, user, dir+"/"+name, 20<<20)
		if err != nil {
			return nil, err
		}
		width, height := imageDimensions(data)
		size := int64(len(data))
		day, err := s.reserveUserUploadQuota(user.ID, size)
		if err != nil {
			return nil, err
		}
		resource, stored, err := s.storeResource(user.ID, "image", "face-"+name, "image/jpeg", size, width, height, 0, bytes.NewReader(data), nil, false)
		if err != nil || !stored {
			s.releaseUserUploadQuota(user.ID, day, size)
		} else {
			s.commitUserUploadQuota(user.ID, size)
		}
		if err != nil {
			return nil, err
		}
		ids = append(ids, resource.ID)
	}
	return ids, nil
}

var shortDramaAgeNumber = regexp.MustCompile(`\d+`)

// shortDramaAgeYears 从「75-year-old」「sixty-something」读出大约几岁，读不到回 0。
func shortDramaAgeYears(age string) int {
	lower := strings.ToLower(age)
	if m := shortDramaAgeNumber.FindString(lower); m != "" {
		n := 0
		fmt.Sscanf(m, "%d", &n)
		return n
	}
	for word, n := range map[string]int{"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90} {
		if strings.HasPrefix(lower, word) {
			return n + 4
		}
	}
	return 0
}

func shortDramaAgeWas(prev string) string {
	if strings.TrimSpace(prev) == "" {
		return "at another age"
	}
	return "as " + articleFor(prev) + " " + strings.TrimSpace(prev) + " person"
}

func shortDramaAgeNow(age, prev string) string {
	now, was := shortDramaAgeYears(age), shortDramaAgeYears(prev)
	switch {
	case now > 0 && was > 0 && now > was:
		return fmt.Sprintf("as %s %s, about %d years older than in the reference", articleFor(age), age, now-was)
	case now > 0 && was > 0 && now < was:
		return fmt.Sprintf("as %s %s, about %d years younger than in the reference", articleFor(age), age, was-now)
	}
	return "as " + articleFor(age) + " " + age
}

// shortDramaAgeChanges 说清楚这段年纪该变的地方，免得模型照抄参考图。
func shortDramaAgeChanges(age, prev string) string {
	now, was := shortDramaAgeYears(age), shortDramaAgeYears(prev)
	if now == 0 || was == 0 || now == was {
		return "Hair, skin, lines, weight and posture change the way they naturally do over the years."
	}
	if now > was {
		return "Age them visibly: hair and any beard much greyer or white and thinner, deeper wrinkles at the eyes, mouth and forehead, looser skin at the jaw and neck, thinner lips, age spots, a slightly more tired posture."
	}
	if now <= 12 {
		return "Make them a real child: a small rounded face with soft full cheeks, a small nose, smooth skin with no lines or stubble, a child's slim neck and narrow shoulders, child-sized head-to-body proportions."
	}
	if now < 20 {
		return "Make them a teenager: a softer, less defined jaw, smooth young skin with no lines or stubble, fuller cheeks, a slimmer youthful build."
	}
	return "Make them visibly younger: smooth firm skin with no deep lines, darker fuller hair, a firmer jaw and fuller cheeks."
}

func articleFor(age string) string {
	lower := strings.ToLower(strings.TrimSpace(age))
	if lower != "" && (strings.ContainsRune("aeiou8", rune(lower[0])) || strings.HasPrefix(lower, "11-") || strings.HasPrefix(lower, "18-")) {
		return "an"
	}
	return "a"
}
