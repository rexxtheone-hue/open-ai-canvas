package app

import "testing"

func strPtr(value string) *string { return &value }

func TestShortDramaProjectLifecycle(t *testing.T) {
	svc, db := newStudioTestService(t)
	if _, err := svc.CreateShortDramaProject("user-a", ShortDramaProjectInput{ScriptText: strPtr("  ")}); err == nil {
		t.Fatal("empty script must be refused")
	}
	created, err := svc.CreateShortDramaProject("user-a", ShortDramaProjectInput{ScriptText: strPtr("INT. ROOM - NIGHT\r\nHello."), ScriptFileName: strPtr("your-jet_script.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if created.Title != "Your Jet Script" || created.AspectRatio != "9:16" || created.Style != "realism_cinematic" || created.Status != "draft" || created.ScriptText != "INT. ROOM - NIGHT\nHello." {
		t.Fatalf("unexpected project %+v", created)
	}
	if _, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{AspectRatio: strPtr("2:1")}); err == nil {
		t.Fatal("unknown ratio must be refused")
	}
	if _, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{Style: strPtr("watercolour")}); err == nil {
		t.Fatal("unknown style must be refused")
	}
	updated, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{AspectRatio: strPtr("16:9"), Style: strPtr("k_drama")})
	if err != nil || updated.AspectRatio != "16:9" || updated.Style != "k_drama" {
		t.Fatalf("update failed %+v %v", updated, err)
	}
	if _, err := svc.ShortDramaProject("user-b", created.ID); err == nil {
		t.Fatal("another user must not read the project")
	}
	list, err := svc.ShortDramaProjects("user-a")
	if err != nil || len(list) != 1 || list[0].ScriptText != "" {
		t.Fatalf("list should hold one project without the script %+v %v", list, err)
	}
	if err := db.Model(&updated.ShortDramaProject).Update("status", "analyzing").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{ScriptText: strPtr("new")}); err == nil {
		t.Fatal("script must be locked once analysis starts")
	}
	if renamed, err := svc.UpdateShortDramaProject("user-a", created.ID, ShortDramaProjectInput{Title: strPtr("Between Scrubs and Silk")}); err != nil || renamed.Title != "Between Scrubs and Silk" {
		t.Fatalf("rename must stay allowed %+v %v", renamed, err)
	}
	if err := svc.DeleteShortDramaProject("user-b", created.ID); err == nil {
		t.Fatal("another user must not delete the project")
	}
	if err := svc.DeleteShortDramaProject("user-a", created.ID); err != nil {
		t.Fatal(err)
	}
}
