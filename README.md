# Arza

Your personal library on your own server, built for you and the AI you already use.

Put your notes, files, photos, music, schedule, media and trackers in one place. Use them directly in the web and
Android apps, or connect your own AI over MCP so it can search, read and update your library without turning it into
unstructured slop.

Underneath is a type-checked library: every item follows a strict schema, and every change is recorded with who made it
(you or an AI) and can be undone.

## What it holds

- **Notes:** Markdown in folders with links (`arza:<id>`) to anything else in your library. Use them for
  scratch pads, long-term docs, wishlists, quotes, or a pinned context note for your AI.
- **Schedule:** Calendar events, tasks and reminders in one place, with phone notifications.
- **Files and photos:** Real folders for documents, archives and photo galleries. Text-bearing files (PDFs, DOCX, EPUBs,
  plain text) are indexed quietly for full-text search; over MCP your AI can also inspect, create, extract, merge, and
  convert library files (PDFs, images, ZIPs, audio/video) into new files without overwriting originals. Photos support
  favourites, 90° rotation, On This Day memories, and duplicate review. Files can link to library items and be locked
  away from AI.
- **Music:** Your own audio library, streamable on the web and synced offline to Android, with play-count and listening
  history stats.
- **Media:** Books, movies, TV shows, games, podcasts and articles, filled in automatically from open catalogs (Open
  Library, Wikipedia and Wikidata, TVmaze, Apple Podcasts) with no API keys. Airing shows and podcasts refresh
  automatically with an Up Next shelf, books support picking an Open Library edition, same-type titles can be grouped
  into ordered series (optionally collapsed on the shelf), and every item holds your notes.
- **Ledgers:** Money (accounts, transactions, budgets, recurring bills with ECB exchange rates) and training and body
  (workouts and Android Health Connect).

## Connect your AI

Arza has no built-in chat and holds no AI keys. Connect the AI apps you already use over MCP (`/mcp`) using OAuth or an
API token. Pin a note to expose it as standing context (`arza://context`). Every tool is listed directly with read-only
and destructive hints, and every write is logged in Recent activity and can be undone.

An optional small desktop tray service connects your computers to Arza so your AI can act on them over MCP when you
enable **Can use my computers** (off by default).

## Apps

- **Web:** Built into the server.
- **Android:** Native Kotlin companion app for Today's schedule and reminders, Markdown notes with `arza:` links, photo
  timeline and automatic camera roll backup, files, Up Next and article reader, Health Connect sync, share-in capture,
  and offline music with Now Playing queue. Download the APK from GitHub releases.
- **Desktop tray:** Small background Go service for Linux, macOS and Windows that links your computer to MCP. Pair it
  with `arza-tray pair`, then `arza-tray install` starts it at login.

## Self-hosting

Arza is single-user and runs as one container or static binary with SQLite. Everything lives in one data folder, or in an
S3-compatible bucket for disk-less hosts and off-server backups. Export anytime as a full restorable backup or a readable
archive (Markdown notes, `.ics` calendar, and files by real name).

```sh
mkdir arza && cd arza
curl -fsSLO https://raw.githubusercontent.com/hrayki/arza/main/docker-compose.yml
docker compose up -d
```

On first start, the server logs a one-time invitation link to create your account (username and password). You can also
generate one at any time with `arza invite`. [Self-hosting](docs/self-hosting.md) has the rest.

## Contributing

Bug reports, fixes and features are welcome. Before a large change, open an issue to talk it through first.

- **Bugs:** open an issue with how to reproduce it, what you expected, and what happened.
- **Security:** see [SECURITY.md](SECURITY.md); don't open an issue.
- **Pull requests:** see [Development](docs/development.md) and [AGENTS.md](AGENTS.md).

By contributing, you agree that your contribution is licensed under the [MIT licence](LICENSE).

## Learn more

- [Self-hosting](docs/self-hosting.md) and [configuration](docs/configuration.md)
- [Architecture](docs/architecture.md) and [design](DESIGN.md)
- [Development](docs/development.md)
- [Security](SECURITY.md)

## Licence

[MIT](LICENSE). EB Garamond and Source Sans 3 are under the SIL Open Font License; their licences ship with the apps.
