# Notes for AI agents

Read [docs/development.md](docs/development.md), [docs/architecture.md](docs/architecture.md) and [DESIGN.md](DESIGN.md)
before changing code.

## How to work

- Run `pnpm dev` and verify changes against the running server (`dev` / `arza-dev-password`).
- No code comments; put architectural notes in `docs/architecture.md`.
- Keep `AGENTS.md` and `docs/*` true in the same change without asking; ask before changing `README.md`, `DESIGN.md`,
  or MCP tool descriptions.

## Before finishing

- Ensure `pnpm check` passes. It covers format, lint, types, tests and builds for the server, web and Android.
  [Checks](docs/development.md#checks) says what to do when one fails. After changing HTTP handlers or
  `internal/domain`, run `pnpm gen:api`.
- Never raise a number in `scripts/guard.json`. When `pnpm check` says one went down, lower it.
- Verify changes live, not just compiled: API, MCP, web at `1280px` and `390px`, and Android as applicable.
- Report what you verified and anything you could not check.
