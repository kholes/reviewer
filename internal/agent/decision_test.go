package agent

import "testing"

func TestPreferIssueKey(t *testing.T) {
	got := PreferIssueKey("DEL", []string{"SB-1", "DEL-9"})
	if got != "DEL-9" {
		t.Fatalf("got %s", got)
	}
}

func TestEvaluateApprove(t *testing.T) {
	in := GateInput{
		ReviewedSHA:           "abc",
		CurrentSHA:            "abc",
		RequireCurrentHeadSHA: true,
		RequireTraceability:   true,
		BlockingMinimum:       "HIGH",
		Model: RequirementModel{
			Requirements: []Requirement{{ID: "REQ-001", Mandatory: true}},
		},
		Analysis: ReviewAnalysis{
			Traceability: []Traceability{{Requirement: "REQ-001", Status: StatusImplemented}},
		},
		CIStatus:          map[string]string{"test": "success"},
		RequiredCI:        []string{"test"},
		RequireRelevantCI: true,
		LLMDecision:       DecisionApprove,
	}
	got := Evaluate(in)
	if got.Decision != DecisionApprove {
		t.Fatalf("decision=%s failures=%v", got.Decision, got.Failures)
	}
}

func TestEvaluateSpecConflict(t *testing.T) {
	in := GateInput{
		ReviewedSHA: "abc",
		CurrentSHA:  "abc",
		Model: RequirementModel{
			SpecConflicts: []SpecConflict{{ID: "SPEC_CONFLICT-001", Description: "SDS vs AC"}},
		},
		LLMDecision: DecisionApprove,
	}
	got := Evaluate(in)
	if got.Decision != DecisionNeedsDiscussion {
		t.Fatalf("decision=%s", got.Decision)
	}
}

func TestEvaluateBlockingFinding(t *testing.T) {
	in := GateInput{
		ReviewedSHA:     "abc",
		CurrentSHA:      "abc",
		BlockingMinimum: "HIGH",
		Analysis: ReviewAnalysis{
			Findings: []Finding{{ID: "F-001", Severity: "CRITICAL", Confidence: "HIGH", Problem: "authz missing"}},
		},
		LLMDecision: DecisionApprove,
	}
	got := Evaluate(in)
	if got.Decision != DecisionRequestChanges {
		t.Fatalf("decision=%s", got.Decision)
	}
}

func TestEvaluateStaleSHA(t *testing.T) {
	in := GateInput{
		ReviewedSHA:           "aaa",
		CurrentSHA:            "bbb",
		RequireCurrentHeadSHA: true,
		LLMDecision:           DecisionApprove,
	}
	got := Evaluate(in)
	if got.Decision != DecisionRequestChanges {
		t.Fatalf("decision=%s failures=%v", got.Decision, got.Failures)
	}
}

func TestParseRequirementModel(t *testing.T) {
	raw := `# Requirement Model
` + "```json\n" + `{
  "requirements": [{"id":"REQ-001","category":"Correctness","requirement":"timeout","mandatory":true}],
  "spec_conflicts": []
}` + "\n```"
	model, err := ParseRequirementModel(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Requirements) != 1 || model.Requirements[0].ID != "REQ-001" {
		t.Fatalf("%+v", model.Requirements)
	}
}
