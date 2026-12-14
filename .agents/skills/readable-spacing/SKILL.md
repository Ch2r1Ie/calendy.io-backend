---
name: readable-spacing
description: Use whenever you write, generate or edit Go code in the calendy.io backend. Requires blank lines between logical steps so code never comes out as one dense block. Apply to new functions, handlers, repo queries, tests and any edit that adds more than a couple of lines.
---

# Readable spacing

Generated code must be easy for a human to scan. Never output a function as
one solid block of lines. Use blank lines to separate ideas, the way a person
writes paragraphs.

`gofmt` allows any number of single blank lines (and collapses runs of more
than one), so this is purely a readability rule. Keep gofmt-clean.

## Rules

1. **One blank line between logical steps.** Group lines that do one job
   (validate, load, compute, save, respond). Put a blank line between groups.

2. **Blank line before `return`** when the function has more than a couple of
   lines above it. A lone `return` right after an `if` block needs no extra gap.

3. **Blank line after every `if err != nil { ... }` block** that is followed by
   new work. The error check closes a step.

4. **Blank line before and after** `for`, `switch`, `select`, `go func`,
   `defer`-heavy setup and any multi-line block, unless it is the first or last
   statement in its scope.

5. **Declarations first, then logic.** Separate a run of `var`/`:=` setup from
   the code that uses it.

6. **Blank line between top-level declarations** (funcs, types, consts), and
   between struct fields that belong to different concerns.

7. **Separate table-test cases and long composite literals** by field groups
   when it helps reading; keep short literals compact.

8. **Do not over-space.** No blank line between a call and the `if err` that
   checks it, no blank lines inside tiny three-line functions, and never two
   in a row.

## Example

Dense (do not write this):

```go
func (s *Service) Cancel(ctx context.Context, userID, bookingID int64) error {
	b, err := s.repo.Booking(ctx, bookingID)
	if err != nil {
		return technical(ctx, "load booking", err)
	}
	if b.HostID != userID {
		return &app.Err_NotFound
	}
	if b.Status == StatusCancelled {
		return nil
	}
	if err := s.repo.SetStatus(ctx, bookingID, StatusCancelled); err != nil {
		return technical(ctx, "cancel booking", err)
	}
	s.forgetBusy(userID)
	return nil
}
```

Readable (write this):

```go
func (s *Service) Cancel(ctx context.Context, userID, bookingID int64) error {
	b, err := s.repo.Booking(ctx, bookingID)
	if err != nil {
		return technical(ctx, "load booking", err)
	}

	if b.HostID != userID {
		return &app.Err_NotFound
	}

	if b.Status == StatusCancelled {
		return nil
	}

	if err := s.repo.SetStatus(ctx, bookingID, StatusCancelled); err != nil {
		return technical(ctx, "cancel booking", err)
	}

	s.forgetBusy(userID)

	return nil
}
```

## Scope

- Applies to code you write or change. Do not reformat untouched code just to
  add spacing; that bloats diffs.
- If an edit lands in a dense existing function, match the surrounding style
  unless you are rewriting most of it.
- Comments: keep them short and only where the reason is not obvious. Put a
  comment directly above the step it describes, after the blank line.
