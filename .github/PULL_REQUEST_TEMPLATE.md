## Summary

<!-- Briefly describe what this PR changes and why. Link related issue(s) if any. -->

## Type of change

- [ ] Bug fix
- [ ] New feature (issue discussed first if large)
- [ ] Documentation / governance
- [ ] Refactor / maintenance
- [ ] Security fix (please use GitHub Security Advisories for undisclosed issues)

## Checklist

- [ ] `make lint` passes (`go vet ./...`, `golangci-lint run ./...`, `go-arch-lint check`)
- [ ] `go-arch-lint check` passes (no bounded-context or hexagonal layer violations)
- [ ] `make test-short` passes (`go test -race -short -count=1 ./...`)
- [ ] `make build-web` passes (if `web/` was modified)
- [ ] `tests/e2e-playwright/specs/00-security-invariants.spec.ts` is **untouched** (no deletions, skips, or relaxed assertions)
- [ ] Relevant tests and documentation (`docs/`, `skills/capsilo-mcp/`) are updated if behavior changed
- [ ] I agree that my contribution is licensed under **GNU AGPL-3.0** (`LICENSE`)
