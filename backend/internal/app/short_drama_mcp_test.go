package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShortDramaRunFolder(t *testing.T) {
	for in, want := range map[string]string{
		"~/short-drama/dinding-k3f9":           "/home/user/short-drama/dinding-k3f9",
		"/home/user/short-drama/dinding-k3f9/": "/home/user/short-drama/dinding-k3f9",
	} {
		if got, err := shortDramaRunFolder(in); err != nil || got != want {
			t.Fatalf("%s -> %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"~/short-drama", "/home/user/other/x", "~/short-drama/a/../../etc", "/tmp/short-drama/x"} {
		if _, err := shortDramaRunFolder(in); err == nil {
			t.Fatalf("%s accepted", in)
		}
	}
}

func TestShortDramaRunNeedsVoiceAndAttach(t *testing.T) {
	raw := `{"characters":[
		{"id":"hamid","name":"Hamid","age":"62-year-old","voice":"a man's voice of about 62, deep"},
		{"id":"nur","name":"Nur","age":"9-year-old","voice":"a girl's light voice"},
		{"id":"kumar","name":"Kumar","age":"40-year-old","voice":"a man's voice of about 40, dry"},
		{"id":"lim","name":"Lim","age":"58-year-old","voice":""}],
	"clips":[{"n":1,"audio":[{"who":"hamid"},{"who":"nur"},{"who":"kumar"}]},{"n":2,"audio":[{"who":"hamid"},{"who":"nur"},{"who":"lim"}]},{"n":3,"audio":[{"who":"lim"}]}]}`
	var plan shortDramaRunPlan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatal(err)
	}
	need, skip := plan.needsVoice()
	if len(need) != 1 || need[0] != "hamid" {
		t.Fatalf("need = %v", need)
	}
	if skip["nur"] == "" || skip["kumar"] == "" || skip["lim"] == "" {
		t.Fatalf("skip = %v", skip)
	}
	params := map[string]any{"model": "seedance_2_5", "prompt": "S1 Hamid, a man's voice of about 62, deep, angry: \"Keluar!\"", "medias": []any{map[string]any{"value": "img", "role": "image_references"}}}
	out, attached := attachShortDramaVoices(params, plan.speakers(1), plan.cards(), func(who string) (string, float64, bool) {
		if who == "hamid" {
			return "res-hamid", 6.8, true
		}
		return "", 0, false
	})
	if len(attached) != 1 || !strings.Contains(out["prompt"].(string), "in the voice of audio 1, a man's voice of about 62") {
		t.Fatalf("out = %v, attached = %v", out, attached)
	}
	if medias := out["medias"].([]any); len(medias) != 2 || medias[1].(map[string]any)["role"] != "audio_references" {
		t.Fatalf("medias = %v", medias)
	}
	if params["prompt"] == out["prompt"] {
		t.Fatal("the request file's params must not change")
	}
	if shortDramaRunArgsRef.FindStringSubmatch("sandbox:/home/user/short-drama/dinding-k3f9/args/clips-1.json#/requests") == nil {
		t.Fatal("clips ref not matched")
	}
	if shortDramaRunArgsRef.FindStringSubmatch("sandbox:/home/user/onetake/args/takes-1.json#/requests") != nil {
		t.Fatal("other workflows must not match")
	}
}
