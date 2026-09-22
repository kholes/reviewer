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
