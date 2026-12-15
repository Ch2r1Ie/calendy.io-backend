---
name: no-code-comments
description: Follow the calendy.io backend convention for comments when writing or editing Go code.
---

# Go comment convention

Keep new Go code free of explanatory comments. Preserve compiler and tool directives
such as `//go:build`, `//go:embed`, and `//go:generate`, and any comments required
for correct tool behavior. Do not remove existing comments unrelated to the task.

Express behavior through clear code and document endpoint contracts or important
invariants in the relevant `spec/` file. When changing an existing comment, retain
any necessary context in documentation before removing it.

Use `gofmt -l .`, `go vet ./...`, and `go build ./...` to check Go changes. The
bundled TypeScript comment checker is for frontend files, not this backend.
