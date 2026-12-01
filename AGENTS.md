# Notes for AI agents

Read [docs/development.md](docs/development.md), [docs/architecture.md](docs/architecture.md) and [DESIGN.md](DESIGN.md)
before changing code.

## How to work

- Run `pnpm dev` and verify changes against the running server (`dev` / `arza-dev-password`).
- Avoid code comments unless omitting one would hide a non-obvious constraint. Put architectural notes in
  `docs/architecture.md`.
- Ask before changing `README.md`, `docs/*`, `DESIGN.md`, `AGENTS.md` or MCP tool descriptions.

## Before finishing

- Update docs if behaviour changed (with approval).
- Ensure `pnpm check` passes (`gofmt`, `go vet`, `staticcheck`, Go tests, Prettier, TypeScript, design check, knip, web
  build, tray build, Android build, lint and unit tests). After changing HTTP handlers, run `pnpm gen:api`.
- Verify changes live, not just compiled: API, MCP, web at `1280px` and `390px`, tray and Android as applicable.
- Report what you verified and anything you could not check.
