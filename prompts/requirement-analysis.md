# Requirement Analysis Prompt

## Goal
Ubah SDS Confluence + Jira menjadi requirement model yang dapat dipakai code reviewer. Jangan review code pada tahap ini.

## Inputs
- Jira issue, description, AC, linked issues.
- Approved SDS dan version/revision bila tersedia.
- Explicit API/Event/DB contracts dan ADR yang direferensikan.
- Repository-specific requirement mapping.

## Procedure
1. Catat source/version/reference.
2. Terapkan source-of-truth precedence.
3. Extract only testable/actionable requirements.
4. Assign `REQ-001...`.
5. Kelompokkan: functional, business rule, API/event, DB, integration, security, error handling, observability, compatibility, testing.
6. Tandai mandatory/optional.
7. Catat expected evidence (code/test/CI/config/migration).
8. Deteksi contradiction sebagai `SPEC_CONFLICT-xxx`.
9. Jangan mengisi detail yang tidak tertulis dengan asumsi.

## Output
```markdown
# Requirement Model

## Sources
- Jira: ...
- SDS: ...

## Requirements
| ID | Category | Requirement | Mandatory | Expected Evidence | Source |
|---|---|---|---|---|---|
| REQ-001 | Correctness | ... | Yes | code + test | SDS §... |

## Spec Conflicts
- SPEC_CONFLICT-001: ...

## Open Questions
- ...

## Review Focus
- Highest-risk requirements and affected areas.
```

## Machine Output
After the markdown, emit exactly one fenced JSON block with this schema. Do not wrap the JSON in comments.

```json
{
  "sources": {
    "jira": "KEY — summary",
    "sds": "title @ version"
  },
  "requirements": [
    {
      "id": "REQ-001",
      "category": "Correctness",
      "requirement": "testable statement",
      "mandatory": true,
      "expected_evidence": "code + test",
      "source": "SDS §..."
    }
  ],
  "spec_conflicts": [
    {
      "id": "SPEC_CONFLICT-001",
      "description": "what conflicts and which sources"
    }
  ],
  "open_questions": [],
  "review_focus": []
}
```
