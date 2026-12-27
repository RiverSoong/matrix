# Contributing

Thanks for helping improve Matrix. 中文说明见下方。

## Development

- Go 1.26.0 or newer; the UI uses [Viva](https://github.com/vivaui/viva) (pinned as a public pseudo-version in `go.mod`, no local `replace`).
- `viva` CLI is required only for packaging (`make package`); see `viva.toml` and `README.md` for details.

```bash
make help      # list all targets
make run       # start the desktop app
make check     # gofmt + go vet + go test + headless layout smoke test
make lint      # golangci-lint (v2.16.0 in CI; .golangci.yml)
make package   # package dist/Matrix.app (macOS, ad-hoc signed)
```

Before opening a pull request, run `make check`, `go test -race ./... -count=1` and `golangci-lint run` (config in `.golangci.yml`; CI pins v2.16.0). CI runs the Go checks on Linux, macOS and Windows, lint on Linux, plus `scripts/headless.sh` on macOS.

## Conventions

- Keep the UI bilingual: add new strings to `internal/i18n/keys.go`, `zh.go` and `en.go`; `TestAllLanguagesComplete` fails if any language misses a key.
- Keep the desktop prompt and the MCP Skill's two-axis criteria aligned (`internal/ai/prompt.go` and `.claude/skills/eisenhower-matrix-mcp/`).
- Add or update tests alongside behavior changes; UI layout tests use the Viva headless driver via `newPageDriver`.
- Do not commit local API keys, databases, or personal Viva skills (see `.gitignore`).

## Pull requests and commits

- Prefer small, focused PRs that describe the user-visible change and how it was verified (`make check`, `go test -race ./... -count=1`).
- Commit messages follow a short Conventional Commits prefix, e.g. `feat(mcp): ...`, `ui: ...`, `sec: ...`, `store: ...`, `docs: ...`, `test: ...`.
- Keep `internal/version/version.go` and `viva.toml`'s `version` field in sync when cutting a release, and add an entry to `CHANGELOG.md`.

## 中文说明

开发前请先运行 `make check`（格式、vet、单测、无头布局冒烟）、`go test -race ./... -count=1` 与 `golangci-lint run`。新增界面文案需同时补齐 `internal/i18n/zh.go` 与 `en.go`；提交中请勿包含本机密钥、数据库或个人 Skill。PR 请聚焦单一改动，提交信息使用简短的约定式前缀（如 `feat(mcp): ...`、`ui: ...`、`sec: ...`）；发版时同步 `internal/version/version.go` 与 `viva.toml` 的版本号并更新 `CHANGELOG.md`。
