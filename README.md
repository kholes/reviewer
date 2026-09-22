# Backend Go Autonomous Code Reviewer

AI reviewer multi-repository berbasis SDS Confluence, Jira, source code, dan CI evidence.

## Struktur
```text
backend-reviewer/
├── README.md
├── SKILL.md
├── config/reviewer.yaml
├── policies/{golang,security,database,concurrency,api}.md
├── repositories/example-go-service.yaml
└── prompts/{requirement-analysis,code-review,final-review}.md
```

## Flow
```text
SDS + Jira -> Requirement Matrix -> PR/MR Diff -> Context/Tests/CI
                                           -> Inline Comments
                                           -> Re-review
                                           -> APPROVE / REQUEST_CHANGES / NEEDS_DISCUSSION
```

## Source of Truth
1. Approved SDS
2. Jira Acceptance Criteria
3. Jira Description
4. Explicit API/Event/DB Contract
5. ADR
6. Repository Documentation
7. Existing compatible behavior
8. Implementation

Konflik authoritative source menjadi `SPEC_CONFLICT`; reviewer tidak menebak requirement.

## Lifecycle
1. Resolve repository, PR/MR, base/head SHA, Jira, SDS, discussions, dan pipeline.
2. Jalankan `prompts/requirement-analysis.md`.
3. Review dengan `SKILL.md`, global config, repository config, dan policies.
4. Post hanya actionable/evidence-backed inline comments pada root cause.
5. Setelah commit baru, re-review head SHA terbaru dan existing discussions.
6. Jalankan `prompts/final-review.md`.
7. Simpan audit trail.

## Decision
- `APPROVE`: seluruh mandatory gate PASS.
- `REQUEST_CHANGES`: confirmed blocking implementation finding.
- `NEEDS_DISCUSSION`: spec conflict/ambiguity menghalangi correctness validation.

CI hijau bukan automatic approval. Reviewer tidak boleh approve stale head SHA.

## Repository Baru
```bash
cp repositories/example-go-service.yaml repositories/my-service.yaml
```
Isi repository ID, Jira/SDS mapping, branches, checks, commands, risk flags, architecture, dan integrations. Jangan simpan secret.

## Runtime Permissions
Gunakan least privilege untuk read repo/diff/discussions/CI, read Jira/Confluence, create inline comments, dan submit review decision. Skill ini tidak mengizinkan push/merge/source edit.

## Audit Trail
Simpan `review_id`, repository, PR/MR, base/head SHA, Jira, SDS/version, requirement matrix, files reviewed, findings/comments, CI evidence, decision, dan timestamp.

## Principles
- Correctness over style.
- Evidence over assumption.
- Requirement over preference.
- Root cause over symptom.
- High signal over comment volume.
- No invented findings.
