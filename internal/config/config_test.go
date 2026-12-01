package config

import "testing"

func TestLoadWorkspace(t *testing.T) {
	app, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if app.Global.Reviewer.Mode != "autonomous_review" {
		t.Fatalf("mode=%s", app.Global.Reviewer.Mode)
	}
	if _, ok := app.RepositoryByProject("smpob/tije-smpob-api"); !ok {
		t.Fatal("expected tije-smpob-api repository mapping")
	}
	if app.Prompts["code-review"] == "" || app.Policies["security"] == "" || app.Skill == "" {
		t.Fatal("expected prompts, policies, and SKILL.md")
	}
}
