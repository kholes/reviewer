---
name: review
description: Review a GitLab merge request against a Confluence SDS using the backend reviewer CLI. Use when the user types /review or review and should be asked for the MR link and SDS link.
disable-model-invocation: true
---

# /review

Jalankan backend reviewer. **Hanya review** — jangan commit, push, merge, atau mengedit source repo yang di-review.

## Input

Jika pesan user belum berisi keduanya, tanyakan satu per satu (teks bebas, bukan pilihan):

1. **Link MR** GitLab (wajib), contoh: `https://repo.transjakarta.co.id/smpob/tije-smpob-api/-/merge_requests/128`
2. **Link SDS** Confluence (wajib), contoh: `https://smpobtransjakarta.atlassian.net/wiki/spaces/SDS/pages/123456/...`

Jika salah satu sudah ada di pesan, jangan tanya ulang. Default **dry-run** (tidak menulis ke GitLab). Hanya tambah `--apply` jika user memintanya secara eksplisit.

## Jalankan

Dari root repo ini:

```bash
make build
./bin/reviewer review --mr "<MR_URL>" --sds "<SDS_URL>"
```

Dengan apply:

```bash
./bin/reviewer review --mr "<MR_URL>" --sds "<SDS_URL>" --apply
```

Timeout LLM bisa lama: set shell `block_until_ms` ke 900000.

## Output ke user

Tampilkan Decision, Head SHA, Jira, SDS, jumlah findings, gate failures, dan summary. Jangan dump secret dari `.env`.
