## Summary

<!-- What does this PR change? Keep it short. -->

## Why

<!-- What problem does it solve? Link the issue below. -->

Closes #

## Changes

<!-- Bullet the important changes, not every file. -->

## Verification

<!-- Commands and output, or explain why a check could not run. -->

- [ ] `gofmt -l cmd internal pkg` prints nothing
- [ ] `go build ./...`
- [ ] `go test ./...`
- [ ] `go vet ./...`
- [ ] Web checks, if changed: `pnpm --dir web exec tsc --noEmit` and `pnpm --dir web build`
- [ ] Mobile checks, if changed: `pnpm --dir apps/mobile typecheck` and `pnpm --dir apps/mobile test`
- [ ] `README.md` / `docs/` and `ROADMAP.md` updated for user-facing changes

## Limits

<!-- Known limits, follow-ups, or anything reviewers should know. -->
