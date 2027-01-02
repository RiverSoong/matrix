# Security Policy

## Supported versions

The latest release on `main` receives fixes.

## Local data and credentials

- Matrix is a local desktop application. Tasks, settings, AI endpoint profiles and API keys are stored only in `~/.rskit/matrix/matrix.db` (directory mode `0700`, database and WAL/SHM files mode `0600`), outside the app bundle.
- API keys are never written to source, logs, or the Vercel static landing page. AI endpoint URLs must use `http`/`https` without embedded userinfo or fragments and reject well-known cloud metadata addresses (`169.254.169.254`, `fd00:ec2::254`); endpoint errors strip query parameters before being displayed, so gateway credentials are not surfaced. Database paths are resolved inside `~/.rskit` with symlink escapes refused, and the database file itself may not be a symlink.
- The optional MCP interface listens on loopback (`127.0.0.1`) by default with no token needed. A separate "Require token for local access" setting (`settings["mcp_local_token"]`, default off; CLI `--local-token`) decides whether loopback requests must also present the Bearer token, so a token persisted from an earlier LAN session never blocks local Agents unless explicitly opted in. `matrix mcp-http` refuses non-loopback bind addresses unless `--allow-remote` is passed explicitly. LAN access always requires a 256-bit random Bearer token stored in `settings["mcp_token"]`: generated automatically when enabling "Allow LAN access" or "Require token for local access" in Settings, or running with `--allow-remote`, rotatable via "Regenerate", or supplied via `--token` / `MATRIX_MCP_TOKEN`. Without a token the server refuses all non-loopback (and token-required local) connections; when required, HTTP requests must send `Authorization: Bearer <token>` (constant-time comparison). LAN HTTP has no TLS — enable only on trusted networks and treat the token as a password.
- Browser requests carrying an `Origin` are checked against the socket's local address: loopback sockets accept only loopback origins (DNS-rebinding protection), and non-loopback sockets accept only same-origin requests; bodies over 4 MiB return `413`, responses carry `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`, and cancelled HTTP requests propagate into MCP tool calls (JSON-RPC `-32800`) so work stops before writing.
- The static landing page sets a strict Content-Security-Policy, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Permissions-Policy`, and HSTS via `vercel.json`.
- Automatic updates contact only `https://api.github.com/repos/riversoong/matrix/releases/latest` and HTTPS asset URLs on `github.com` / `objects.githubusercontent.com` / `release-assets.githubusercontent.com`. Redirects to other hosts or plaintext HTTP are refused; set `MATRIX_DISABLE_AUTO_UPDATE=1` to disable all outbound update traffic. Every downloaded archive must match the size and SHA-256 digest in the release's `checksums.txt`, and archive entries are checked for traversal, symlinks and decompression bombs before installation. The macOS helper attempts to clear `com.apple.quarantine` without elevating privileges and documents the manual fallback `sudo xattr -d com.apple.quarantine /Applications/Matrix.app` in the README and release notes for blocked launches (the command is never shown in the app UI).
- CI uses read-only `GITHUB_TOKEN` permissions and release packaging pins the Viva CLI to the version declared in `go.mod`.
- Do not attach your local database or AI configuration to an issue or pull request.

## Reporting a vulnerability

Please report suspected vulnerabilities privately via GitHub Security Advisories ("Report a vulnerability") for this repository, with reproduction steps and impact. Do not disclose details in a public issue until a fix is available.
