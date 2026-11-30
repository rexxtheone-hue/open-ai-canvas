package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShortDramaNeedsLooks(t *testing.T) {
	adults := json.RawMessage(`{"characters":[{"age":38,"being":"human","picture":"sheet"},{"age":null,"picture":"words"}]}`)
	if shortDramaNeedsLooks(adults) {
		t.Fatal("adults and word-only people need no look")
	}
	for _, plan := range []string{
		`{"characters":[{"age":10,"being":"human","picture":"sheet"}]}`,
		`{"characters":[{"age":null,"being":"human","picture":"sheet"}]}`,
		`{"characters":[{"age":40,"being":"creature","picture":"sheet"}]}`,
	} {
		if !shortDramaNeedsLooks(json.RawMessage(plan)) {
			t.Fatalf("protected person needs a look: %s", plan)
		}
	}
}

func TestShortDramaLooksSection(t *testing.T) {
	manual := "intro\n`sandbox_exec` call:\n\n```bash\ncd ~/short-drama/<slug> && cat > jobs.json\n...\n**Whether you can see images: the vision test.** ...\n## Money\nprices"
	got := shortDramaLooksSection(manual)
	if !strings.Contains(got, "vision test") || strings.Contains(got, "prices") || strings.HasPrefix(got, "intro") {
		t.Fatalf("section wrong: %q", got)
	}
}

func TestShortDramaLinesCheckEmbedded(t *testing.T) {
	for _, want := range []string{"LINES: ", "saved as an action", "has no who", "旁白"} {
		if !strings.Contains(shortDramaLinesCheck, want) {
			t.Fatalf("lines check misses %q", want)
		}
	}
}
