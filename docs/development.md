# Development

Requirements: Go 1.26+, Node 24+ with pnpm 12+, and `ffmpeg` (optional `poppler-utils` and `libheif` for PDF/HEIC
helpers). For Android, JDK 17+ and the Android SDK.

`pnpm dev` starts the Go server on `:7700` and the Vite web dev server on `http://localhost:5173`, storing data in
`.local/`. On first run it creates the dev account `dev` (password `arza-dev-password`).

| Command | What it does |
| --- | --- |
| `pnpm dev` | Run server (:7700) and web (:5173) |
| `pnpm dev:reset` | Wipe `.local/` so the next `pnpm dev` starts fresh |
| `pnpm gen:api` | Regenerate `apps/web/src/api/openapi.json` and `schema.d.ts` from Go handlers |
| `pnpm check` | Run all checks: `check:server`, `check:web`, `check:android`, `check:tray` |
| `pnpm test:release` | Run export/import, backup/restore, and pre-migration rollback tests |
| `pnpm build` | Build the web bundle and static `arza` binary into `.local/bin/arza` |
| `pnpm format`, `format:check` | Run Prettier, `gofmt`, and `ktfmt` |
| `pnpm android` | Install the debug APK on an attached Android device/emulator |

## Checking your work

- **API:** Docs at `/api/docs` and spec at `/api/openapi.json`.
- **MCP:** Point an MCP client at `http://localhost:5173/mcp` (or `http://127.0.0.1:7700/mcp`).
- **Web:** Sign in as `dev` / `arza-dev-password` and check at desktop (`1280px`) and phone (`390px`) widths.
- **Tray:** Build and run `apps/tray` against `http://127.0.0.1:7700`.
- **Android:** `pnpm android` installs `app.arza.dev`; sign in at `http://localhost:7700` as `dev`.

## Conventions

- All logic lives in `apps/api/internal/service`. HTTP (`internal/httpapi`), MCP (`internal/mcpserver`), and background
  workers only call into `service`.
- Every write is validated against `internal/domain/types.go` and logged to `activity` with its actor so it can be
  undone.
- Outbound fetches to user-influenced URLs go through `internal/netguard`.
- Every MCP tool is listed directly with `readOnly` and `destructive` hints (no catch-all tool wrappers).
- Locked files and folders are hidden from MCP clients everywhere.
- No code comments unless someone would break something without one; architectural reasons live in
  [architecture.md](architecture.md).
- Web pages follow [DESIGN.md](../DESIGN.md) and pass `apps/web/scripts/check-design.mjs`.
- Android uses native Compose screens (no WebView except article reader) and `ktfmt`.
