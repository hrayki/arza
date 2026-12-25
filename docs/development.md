# Development

Requirements: Go, Node and pnpm, plus Java and the Android SDK for Android. `mise.toml` pins their versions:
[mise](https://mise.jdx.dev) installs them with `mise install`, and CI uses the same ones. The server's tests run
`ffmpeg`, the `poppler-utils` tools and `heif-convert`, and the web's tests run Chromium. On Ubuntu 24.04:

```sh
sudo apt-get install ffmpeg poppler-utils libheif-examples libheif-plugin-libde265
pnpm install
pnpm --filter web exec playwright install --only-shell chromium
```

`heif-convert` can't read HEIC without `libheif-plugin-libde265`.

`pnpm dev` starts the Go server on `:7700` and the Vite web dev server on `http://localhost:5173`, storing data in
`.local/`. On first run it creates the dev account `dev` (password `arza-dev-password`).

| Command                                           | What it does                                                                                                                                       |
| ------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| `pnpm dev`                                        | Run server (:7700) and web (:5173)                                                                                                                 |
| `pnpm dev:reset`                                  | Wipe `.local/data` so the next `pnpm dev` starts fresh                                                                                             |
| `pnpm dev:seed`                                   | Add a large library to `.local/data`: 20,000 photos, 10,000 episodes, 5,000 files and tracks, 3,000 notes, tasks and events. Stop `pnpm dev` first |
| `pnpm gen:api`                                    | Write `openapi.json` and the web's `schema.d.ts` (both in `apps/web/src/api`) and Android's `Schema.kt` from the server's code                     |
| `pnpm check`                                      | Run every check at the same time and list the ones that failed                                                                                     |
| `pnpm check:server`, `check:web`, `check:android` | Run one part of the checks, as CI does                                                                                                             |
| `pnpm --filter web exec vitest`                   | Run the web's tests again on every change                                                                                                          |
| `pnpm test:e2e`                                   | Run the end-to-end tests verbosely (export/import, backup/restore, upgrades, permissions)                                                          |
| `pnpm build`                                      | Build the web bundle and static `arza` binary into `.local/bin/arza`                                                                               |
| `pnpm format`, `format:check`                     | Run Prettier, `gofmt`, and `ktfmt`                                                                                                                 |
| `pnpm android`                                    | Install the debug APK on an attached Android device/emulator                                                                                       |

## Adding a property, a detail or a type

`apps/api/internal/domain/items.go` describes each type of item once: its properties, which you and AI clients set, and
its details (`metadata`), which only the server sets. The checks on a write, the OpenAPI file, the types in the web and
Android apps and what the MCP tools say all come from there.

- **A property or detail** is a field of the type's `Properties` or `Metadata` struct, with its `json` name and one
  sentence of `doc`. Its Go type says what it holds: `Date`, `Instant`, `Ref` with `to:"artist"`, one of the enums, or
  a plain type, with `min` and `max` if it has limits. A `*int` is an optional number, where 0 and not set differ.
  `internal:"true"` keeps a detail that only the server uses out of
  the API's description.
- **An enum value** is a constant in `kinds.go`, listed in the enum's `Values`.
- **A type** is a constant in `kinds.go`, its two structs and an entry in `registry`.

Then run `pnpm gen:api` and `pnpm check`. Whatever used a renamed field, or has to handle a new type or enum value, no
longer compiles.

- **Go** reads with `domain.Read[domain.TaskProperties](item.Properties)` and changes with `domain.Edit` or
  `domain.Patch`. Stored keys the struct doesn't know stay as they are.
- **The web** gets the fields by checking `item.type === "task"`, and its types from `@/api/schema`.
- **Android** gets them with `is TaskEntity`. The app may be older or newer than its server, so it reads whatever it is
  given: what is missing is empty, false or null, an enum value it doesn't know is null, and an item of a type it
  doesn't know is an `UnknownEntity`. Pass a request's fields by name: they are in alphabetical order.

Android's tests read answers recorded from the server. When an answer changes, record them again:

```sh
go -C apps/api test ./internal/e2e -run TestAnswersAreWhatTheDescriptionSays \
  -record ../../../android/app/src/test/resources/answers
```

## Checking your work

- **API:** Docs at `/api/docs` and spec at `/api/openapi.json`.
- **MCP:** Point an MCP client at `http://localhost:5173/mcp` (or `http://127.0.0.1:7700/mcp`).
- **Web:** Sign in as `dev` / `arza-dev-password` and check at desktop (`1280px`) and phone (`390px`) widths.
- **Android:** `pnpm android` installs `app.arza.dev`; sign in at `http://localhost:7700` as `dev`.

## Checks

`scripts/check.mjs` lists the checks. These need something from you when they fail:

- **icons:** Android's `ui/Lucide.kt` doesn't match the web's icons. Run `node scripts/gen-icons.mjs` and commit the
  result.
- **openapi, schema:** `apps/web/src/api` or Android's `Schema.kt` doesn't match the server's code. Run `pnpm gen:api`
  and commit the result.
- **versions:** a tool's version in `go.mod`, `package.json`, `Dockerfile` or a workflow differs from `mise.toml`.
- **guard:** `scripts/guard.mjs` counts ignored Go errors, sleeps in Go tests (`synctest.Sleep` uses a fake clock and is
  fine), programs the server starts outside `internal/files/run.go`, SQL outside `internal/store` and `internal/db`,
  `internal/store` imported by the HTTP API or MCP server, TypeScript casts that turn checking off, direct browser
  storage, server addresses written by hand in the Android app, Kotlin `!!` and code comments, and compares each count
  with its number in `scripts/guard.json`. When a count goes up, the check names the new places and what to write
  instead. When it goes down, lower the number. `node scripts/guard.mjs "Kotlin !!"` lists every place of one pattern.
- **lint:** oxlint's rules are in `.oxlintrc.json`. An exception goes on the line above, with its reason:
  `// oxlint-disable-next-line react/exhaustive-deps -- the reason`.

The web's tests sit beside the code: `*.test.ts` runs in Node and `*.browser.test.ts` in Chromium.
The web and Android apps each read a typed task ("Pay rent every month 9am") and work out what Home says about a day with
their own code. Both test suites read the examples in `testdata/quick-add.json` and `testdata/day.json`, so add one there
when you change what is understood or said. How dates are written is in `testdata/dates.json` in the same way, and what
Recent activity says about a change in `testdata/activity.json`.

Android's tests run on the computer, without a phone. `FieldTest` draws Compose there with Robolectric to read what
TalkBack is told, and downloads Android's classes (200 MB) the first time.

`apps/web/test/mcp-views` opens the MCP views in a sandboxed frame, as an MCP host does, with a fake host around them.

The web is checked with TypeScript 7. The root `package.json` keeps TypeScript 5.9 for `openapi-typescript`, which needs
the older compiler API.

`internal/e2e/answers_test.go` compares what the server answers with what the OpenAPI file says, on items with every
field filled in. `internal/store/paths_test.go` and `internal/mcpserver/words_test.go` fail when a query or a tool's
text names a field that doesn't exist.

`internal/store/sql_test.go` calls every method of the store on the real schema, as the owner and as an AI client. It
fails when SQLite doesn't understand a statement, when a piece of SQL never ran, and when a query for an AI client reads
items without leaving out the hidden ones first. A new method that can't run on made-up arguments says there what to
call it with. `internal/service/statements_test.go` fails when a page runs more statements in a larger library.

Tests of the bucket use `internal/s3test`, an S3 server in the test's own process that can go away, ignore or refuse
writes, lose answers, cut downloads short and move its clock. With `testing/synctest`, a two-minute outage takes no
time. `internal/servertest` runs the real server or launcher as a process and talks to it over HTTP.
`apps/api/cmd/arza-launcher/testdata/next` stands in for a later version that upgrades the database and then fails.

CI also builds the container image and runs `node scripts/smoke-image.mjs IMAGE` on it: it creates an account, uploads a
HEIC picture, a PDF and a recording, checks their thumbnail, text and duration, and stops the container.

CodeQL reads Kotlin while it compiles, so `codeql.yml` turns Gradle's build cache off: from a cached compile it reads
nothing.

## Conventions

- All logic lives in `apps/api/internal/service`. HTTP (`internal/httpapi`), MCP (`internal/mcpserver`), and background
  workers only call into `service`.
- Every write is checked against the item's type in `internal/domain` and logged to `activity` with its actor so it can
  be undone.
- A schema change adds the next entry to `migrations` in `internal/db/migrations.go`, bumps `CurrentSchemaVersion`, and
  edits `schema.sql` to match, so new and existing databases end up the same.
- A time stored as text is written with `domain.Timestamp`: UTC with a fixed width, so SQLite sorts and compares it
  right. Days, "today" and "overdue" are worked out in the zone the client sends or else the owner's, never the server's.
- `service` stores a file's content through `s.blobs.begin()`: put the new content, commit the row that names it, then
  `settle`. What no row names after that is deleted, so an error at any point leaves the old file or the new one. A check
  and the change it guards share one `Change`.
- An error the caller should read says why in `internal/domain/errors.go` (`domain.Invalid`, `domain.Refuse`). HTTP and
  MCP both answer with what `Explain` in `internal/service/explain.go` makes of it, and `internal/httpapi/errors.go`
  turns the reason into a status. Any other error is unexpected: it goes to the server's log and the caller only hears
  that something broke.
- MCP tools are added with `add` or `addByID` (`internal/mcpserver/tool.go`), which turn errors and answers into what
  the client gets and refuse an answer over 30 KB. A tool whose answer can grow cuts it with `listed`, `fitting` or
  `textFrom` (`internal/mcpserver/size.go`) and says how to get the rest.
- Outbound fetches to user-influenced URLs go through `internal/netguard`.
- Settings are read in `internal/config` only. A value that can't work is refused there with the setting's name.
- Programs (`ffmpeg`, poppler, libheif) start through `run` in `internal/files/run.go`: they don't see the server's
  environment, which holds keys, and are stopped at a time limit.
- Every MCP tool is listed directly (no catch-all tool wrappers) and does one kind of thing: it reads, writes or fetches
  from outside, because AI apps let their user allow or ask per tool. Its hints in `internal/mcpserver/server.go` are
  true: destructive means it can remove or overwrite something the user wrote or chose, idempotent that calling it again
  changes nothing more, and open world that it reaches a server outside.
- AI clients must not be able to tell that a locked item exists
  ([how access works](architecture.md#inside-the-server)). A new `service` method reads with `s.library.View` and writes
  with `s.library.Change`; `s.library.Owner` is for what only the owner may do. Inside the function you pass to them use
  only the `tx` it gets: the database has one connection, so asking `s.library` for another one there never returns.
- In `internal/store`, a query that returns items ends in `q.sees` or `q.seesID` (`q.seesInScan` is quicker when it
  reads the whole library), and a write first calls `q.reach` with the items it changes.
- A new route, MCP tool or `service` method fails the tests until it is in their tables:
  `internal/e2e/walk_table_test.go` lists what an AI client could try with each route and tool, and
  `internal/e2e/owner_only_test.go` who may call each method.
- No code comments unless someone would break something without one; architectural reasons live in
  [architecture.md](architecture.md).
- The web app reads and writes browser storage only through `apps/web/src/lib/stored.ts`, so signing out can erase all of
  it. `lib/first-theme.js` reads the theme by itself, because it runs before the page is drawn.
- Web pages follow [DESIGN.md](../DESIGN.md) and pass `apps/web/scripts/check-design.mjs`.
- On Android, an editor gets its text and state from `app.editing` (`ui/Saving.kt`) and never saves by itself, and what
  runs for the signed-in account runs inside `account.run`, so signing out stops it. Ask the server inside
  `attempt { }`: `runCatching` also catches a cancelled coroutine and goes on.
- On Android, a screen shows the answer to a question from `data/Questions.kt` with `rememberAnswer`. The question names
  what live updates it is about, whether its answer is kept on the phone, and how it takes in an item that was just
  saved (`holding`). `NotYet` shows loading and failing, and `OutOfDate` says that what is shown is old. After a change
  the app made itself, call `app.answers.changed(item)`. A list whose first row can change starts with `top`, or what
  arrives above that row stays out of sight.
- Android's icons are lucide's, as vectors in `ui/Lucide.kt`. To use a new one, write `Lucide.Name` and run
  `node scripts/gen-icons.mjs`: it writes the ones the code names, from the web's `lucide-react`.
- The page Android draws notes and articles in is built by Gradle (`buildEditor` in `app/build.gradle.kts`) from
  `apps/web/src/android` with `vite.android.config.ts`, whenever something it is made of changed. So an Android build
  needs `pnpm install` first, and says so when `node_modules` is missing or older than `pnpm-lock.yaml`. A debug build's
  page can be inspected at `chrome://inspect`.
- Android uses native Compose screens and `ktfmt`. A release APK needs a signing key: `ARZA_ANDROID_SIGNING` points at
  a `keystore.properties` (storeFile, storePassword, keyAlias, keyPassword); without one the release build fails. Push
  needs `apps/android/app/google-services.json`; without it the app builds and runs without push. Phones register by
  Firebase installation ID, which fails without `firebase_messaging_installation_id_enabled` in the manifest.

## Releases

Work gathers on `next`, and `main` moves to it for a release. Pushing a tag `vX.Y.Z` that matches `VERSION` runs the
release workflow. The release notes are the tag's own message: its subject on the first line, an empty line, then the
notes in Markdown. A tag without notes stops the workflow before anything is built.

```bash
git tag -a vX.Y.Z --cleanup=verbatim -F notes.md
```

The workflow signs the server binaries with two keys, Ed25519 and ML-DSA-87, and builds the container image whose
launcher runs only binaries carrying both signatures. `arza-launcher keygen ed25519 FILE` and
`arza-launcher keygen ml-dsa-87 FILE` each write a new private key to FILE and print its public half. The private keys
are the `release` environment's secrets `RELEASE_SIGNING_KEY` and `RELEASE_MLDSA_SIGNING_KEY`; the public halves are the
repository variables `RELEASE_PUBKEY` and `RELEASE_MLDSA_PUBKEY`. The workflow publishes nothing when a key
is missing, a signature doesn't match its public half, or a part doesn't build.
