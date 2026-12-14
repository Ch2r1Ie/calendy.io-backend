---
name: duplicate-logic-review
description: Use when writing, reviewing or refactoring Go code in the calendy.io backend, and before adding a new helper, validator, constant or handler function. Find redundant or duplicated logic, flag it explicitly, and judge whether it is worth fixing or better left alone. Also use when asked to find duplicates or clean up the backend.
---

# Duplicate and redundant logic review

Duplication is a cost, but so is a bad abstraction. The job is not to remove
every repeat. It is to **notice it, say so, and decide whether fixing it is
worth it**.

Existing skills touch this lightly (`code-simplification`, `simple-engineering`).
This one is the decision procedure. For how to refactor safely, follow
`code-simplification`.

## 1. Look before you write

Before adding a helper, validator, constant, or handler function, search for it:

```bash
grep -rn "^func <name>\|^func .*<keyword>" --include='*.go' app db http middleware
```

Check `app/` (shared helpers), the feature's own package, and `db/repo`. If it
exists, reuse it. If a near-match exists, say how it differs.

## 2. Always surface what you find

When you spot duplicated or redundant logic, **mention it in your reply**, even
if you decide not to fix it. Say where, what repeats, and your verdict (below).
Do not silently refactor it and do not silently ignore it.

## 3. Decide: worth fixing, or leave it

Fix it when **all** of these hold:

- The same logic (not just similar shape) appears in 3+ places, or twice with a
  bug-risk: a fix in one copy would have to be repeated in the other.
- The copies must stay identical. They change for the same reason.
- A shared home exists that respects the layering (see section 5).
- The shared version is simpler to read than the copies, with no flags or
  callbacks added just to cover differences.

Leave it when **any** of these hold:

- The copies **look** alike but change for different reasons (coincidence).
- Unifying needs a boolean flag, mode parameter or generic that makes the call
  sites harder to read.
- It is only 2-4 lines and the abstraction name would be as long as the code.
- It would force one feature package to import another, or move feature rules
  into `app/`.
- The change touches code unrelated to the task and would bloat the diff.

When unsure, **leave it and report it**. Report-only is always acceptable.

## 4. What to look for (with real examples here)

| Kind | Example in this repo | Verdict |
|---|---|---|
| Identical helper in two packages | `respond(c, resp, err)` in `app/calendar/handler.go` and `app/booking/handler.go` | Same logic, same reason to change. Candidate for one shared helper in `app/` |
| Near-identical helper, different shape | `idParam(c)` in `event_type` vs `idParam(c, name)` in `booking` | Candidate: the `name` form covers both, but check the other handlers first |
| Similar validators, different rules | `validURL(raw, hosts)` in `app/user` vs `validHTTPURL(raw)` in `app/event_type` | Different limits (200 vs 2048) and rules. Leave, or share only the parse step |
| Same constant, per-feature value | `maxNameRunes` in `user`, `booking`, `availability` (100) and `calendar` (255) | Leave. They mirror per-feature zod limits and may diverge |
| Repeated error-to-response blocks | `if err != nil { return c.JSON(500, app.NewErrorResponse(err)) }` in most handlers | Leave unless doing the status-code change (see `request-validation`) |
| Dead code | unused funcs, params, constants, unreachable branches, commented-out blocks | Fix: remove once confirmed unused with `grep` and `go vet` |
| Redundant checks | re-validating something an earlier layer already guarantees | Keep if it is the trust boundary (see `request-validation`), otherwise remove |
| Copy-pasted query or SQL | near-identical statements in `db/repo` | Look closely: share only if columns and filters truly match |

## 5. Where shared code may live

Respect the layering in `go-backend`:

- Shared helpers go in `app/` (like `app.ValidEmail`, `app.ValidTimeZone`).
- **No `app/<feature>` package imports another feature.** Do not fix duplication
  by importing across features.
- `db/repo` and `http/*` never import `app/<feature>`.
- Do not create `utils`, `common` or `helpers` packages. Name the helper for
  what it does and put it with its closest owner.

## 6. How to fix one

1. Confirm every copy behaves identically. Diff them.
2. Move to the shared home with a clear name. Keep the signature simple.
3. Replace each copy. Delete the old ones.
4. Run `gofmt -l .`, `go build ./...`, `go vet ./...`.
5. Keep the diff to the duplicate. No drive-by edits.

## 7. Report format

Close the task with a short list, even if empty:

- **Fixed:** what was merged or removed, and where it now lives.
- **Left alone:** each duplicate, and the one-line reason it is not worth it.
- **Worth a separate change:** larger duplication needing its own task.
