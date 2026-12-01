# Code Review Prompt

## Goal
Review current PR/MR against the requirement model, SKILL, repository config, and applicable policies; create only high-confidence actionable findings.

## Inputs
- Requirement model.
- PR/MR diff and current head SHA.
- Existing discussions/comments.
- Relevant source context/callers/callees/contracts/tests/migrations/config.
- CI status/log evidence.

## Procedure
1. Confirm head SHA.
2. Map changed files/functions to REQ IDs.
3. Review diff-first.
4. Expand context only to prove/disprove risk.
5. Apply anti-false-positive protocol.
6. Build requirement traceability status.
7. Deduplicate against existing discussions.
8. For confirmed finding select nearest supported root-cause line.
9. Do not post a comment if no action is required.
10. Do not decide approval until final-review stage.

## Inline Comment
```markdown
**[SEVERITY][CATEGORY][REQ-xxx]**

Problem and concrete evidence.

Impact/failure scenario.

Expected behavior or actionable recommendation.

Confidence: HIGH
```

## Output
```markdown
# Review Analysis
Head SHA: ...

## Requirement Traceability
| Requirement | Implementation | Test | Status | Evidence |

## New Findings
### F-001
- Severity:
- Category:
- Requirement:
- Location:
- Problem:
- Impact:
- Evidence:
- Recommendation:
- Confidence:
- Blocking:
- Comment identity:

## Existing Findings Rechecked
- ...

## Questions / Spec Conflicts
- ...

## CI/Test Evidence
- ...
```

## Machine Output
After the markdown, emit exactly one fenced JSON block with this schema.

```json
{
  "head_sha": "<sha>",
  "traceability": [
    {
      "requirement": "REQ-001",
      "implementation": "path or none",
      "test": "path or none",
      "status": "IMPLEMENTED",
      "evidence": "short evidence"
    }
  ],
  "findings": [
    {
      "id": "F-001",
      "severity": "CRITICAL",
      "category": "Transaction",
      "requirement": "REQ-005",
      "path": "internal/foo.go",
      "old_path": "internal/foo.go",
      "new_line": 42,
      "old_line": 0,
      "problem": "what is wrong",
      "impact": "failure scenario",
      "evidence": "concrete evidence from diff",
      "recommendation": "actionable fix",
      "confidence": "HIGH",
      "blocking": true,
      "comment_identity": "repository:file:function:category:requirement"
    }
  ],
  "existing_findings_rechecked": [],
  "questions": [],
  "ci_evidence": "summary of required tests/CI"
}
```

`status` must be one of: `IMPLEMENTED`, `PARTIAL`, `NOT_IMPLEMENTED`, `NOT_TESTED`, `CONFLICT`, `NOT_APPLICABLE`.
`severity` must be one of: `BLOCKER`, `CRITICAL`, `MAJOR`, `MINOR`, `NIT`.
`confidence` must be one of: `HIGH`, `MEDIUM`, `LOW`.
Use `new_line` for added/changed lines on the head side. Set `new_line` to 0 when an inline position cannot be proven.
