## Summary / 改动说明

<!-- What changes and why? Link the issue if there is one. -->

## Verification / 验证

- [ ] `make check` (gofmt, go vet, go test, headless layout smoke)
- [ ] `go test -race ./... -count=1`
- [ ] `golangci-lint run` (see `.golangci.yml`)
- [ ] Manual UI / MCP smoke check if behavior changed

## Checklist / 检查项

- [ ] UI strings added to both `internal/i18n/zh.go` and `en.go` (if applicable)
- [ ] Tests and headless assertions updated (if applicable)
- [ ] README / Skill / docs updated (if user-visible behavior changed)
- [ ] No secrets, local databases, or personal skills committed
