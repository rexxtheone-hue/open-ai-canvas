package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowInstructionsAppendsBaseMethod(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CANVAS_WORKFLOWS_DIR", root)
	write := func(name, skill string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "SKILL.md"), []byte(skill), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("promo-reel", "---\r\nname: promo-reel\r\ndescription: a reel\r\n---\r\n\r\n# Promo Reel\r\n\r\nMake the reel.\r\n")
	write("viral", "---\nname: viral\ndescription: a remake\nbase: promo-reel\n---\n\n# Viral\n\nRemake it.\n")
	write("orphan", "---\nname: orphan\nbase: missing\n---\n\n# Orphan\n")

	s := &Service{}
	got, err := s.WorkflowInstructions("viral")
	if err != nil {
		t.Fatal(err)
	}
	own := strings.Index(got.Content, "# Viral")
	method := strings.Index(got.Content, "PRODUCTION METHOD. Everything from here on is the promo-reel workflow")
	base := strings.Index(got.Content, "# Promo Reel")
	if own < 0 || method < own || base < method {
		t.Fatalf("viral 的说明后面应接着 promo-reel 的制作方法：%q", got.Content)
	}
	if strings.Contains(got.Content, "name: promo-reel") {
		t.Fatalf("制作方法不该带上它自己的 YAML：%q", got.Content)
	}

	plain, err := s.WorkflowInstructions("promo-reel")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain.Content, "PRODUCTION METHOD") {
		t.Fatalf("没有 base 的工作流不该被改动：%q", plain.Content)
	}

	if _, err := s.WorkflowInstructions("orphan"); err == nil {
		t.Fatal("制作方法不在时应报错，不能只给半份说明")
	}
}
