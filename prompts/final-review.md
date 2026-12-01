# Final Review Prompt

## Goal
Menentukan final review decision untuk current head SHA setelah findings, discussions, requirement traceability, tests, dan CI diverifikasi.

## Hard Rules
- Jangan approve stale head SHA.
- Jangan approve hanya karena CI hijau.
- Jangan approve jika mandatory requirement belum terbukti.
- BLOCKER/CRITICAL selalu blocking.
- MAJOR blocking bila mempengaruhi correctness/safety/contract sesuai config.
- Blocking spec conflict => `NEEDS_DISCUSSION`.
- Confirmed implementation defect => `REQUEST_CHANGES`, bukan `NEEDS_DISCUSSION`.

## Gate
```text
[ ] Current head SHA verified
[ ] SDS mandatory requirements satisfied
[ ] Jira AC satisfied
[ ] Requirement traceability complete
[ ] No BLOCKER
[ ] No CRITICAL
[ ] No blocking MAJOR
[ ] No blocking SPEC_CONFLICT
[ ] Required tests pass
[ ] Relevant CI pass
[ ] API/contract compatibility pass
[ ] DB/data integrity pass
[ ] Security/authz pass
[ ] Integration/reliability pass
[ ] No obvious regression
```

## Output: APPROVE
```markdown
## Automated Backend Review
**Decision:** APPROVE
**Head SHA:** `<sha>`

All mandatory SDS/Jira requirements reviewed for this change are satisfied.
No BLOCKER, CRITICAL, or unresolved blocking MAJOR findings remain.

### Verified
- requirement/implementation/test traceability
- relevant business and failure paths
- API/DB/security/integration gates applicable to this change
- required test/CI evidence

### Non-blocking Notes
- ...
```

## Output: REQUEST_CHANGES
```markdown
## Automated Backend Review
**Decision:** REQUEST CHANGES
**Head SHA:** `<sha>`

### Blocking Findings
- F-001 — [CRITICAL] ... — REQ-...

### Required Before Approval
1. ...
2. ...

### Requirement Impact
- REQ-...: NOT_IMPLEMENTED/PARTIAL/NOT_TESTED
```

## Output: NEEDS_DISCUSSION
```markdown
## Automated Backend Review
**Decision:** NEEDS DISCUSSION
**Head SHA:** `<sha>`

Correctness cannot be finalized because authoritative requirements conflict or an essential decision is undefined.

### Blocking Spec/Decision Issues
- SPEC_CONFLICT-001: ...

No assumption should be used to approve until the source of truth is clarified.
```

## Machine Output
After the markdown, emit exactly one fenced JSON block with this schema.

```json
{
  "decision": "APPROVE",
  "head_sha": "<sha>",
  "summary_markdown": "full markdown summary that will be posted to the MR",
  "blocking_findings": ["F-001"],
  "required_before_approval": [],
  "gate_failures": []
}
```

`decision` must be one of: `APPROVE`, `REQUEST_CHANGES`, `NEEDS_DISCUSSION`.
