# Arza

Your personal library on your own server, for you and the AI you already use.

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/pictures/home-dark.webp">
  <img src="docs/pictures/home.webp" alt="Home in the web app: today's events and tasks, what is overdue, what comes up, the next episode or page, and articles to read">
</picture>
</p>

Arza keeps your notes, calendar, files, photos, music, articles, books, films, shows, games and podcasts in one place.
You use it in the browser, on Android, or through your own AI over MCP. Every change is recorded with who made it, you
or an AI, and can be undone.

## Install

You need Docker with Compose.

```sh
mkdir arza && cd arza
curl -fsSLO https://raw.githubusercontent.com/hrayki/arza/main/docker-compose.yml
docker compose up -d
```

`docker compose logs arza` then shows a one-time link that creates your account.
[Self-hosting](docs/self-hosting.md) covers updates, backups, and HTTPS, which you need away from home and for AI apps
that run elsewhere.

## What it holds

- **Home:** today's events and tasks, what is overdue, the next episode or page, and what to read. You tick, move and
  mark things right there.
- **Calendar:** events, tasks and reminders. Each day has a page with what was planned, finished, written and
  photographed.
- **Notes:** plain Markdown in folders. Pictures, tables, tick boxes, code and maths are drawn as you write, and a note
  can link to anything else in Arza.
- **Articles:** saved from a link and read in Arza, with highlights and notes.
- **Files:** folders, viewers for common formats, and search in the text of PDFs, documents and e-books.
- **Photos:** a timeline with albums and favourites, what you photographed on this day, and duplicates to look through.
- **Music:** your own songs, with playlists and what you played most.
- **Media:** books, films, shows, games and podcasts, with what is next in each. Details come from Open Library,
  Wikipedia, Wikidata, TVmaze and Apple Podcasts, without API keys.

## Connect your AI

Arza has no chat of its own and holds no AI keys. Add `https://your-server/mcp` to an AI app that supports MCP, then
sign in or give it an API token. It can search, read and change your library, and make new files from yours. You can hide
any item or folder from it, and undo what it did in Recent activity.

## Android

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/pictures/phone-dark.webp">
  <img src="docs/pictures/phone.webp" alt="The Android app: Home, a note with a picture, a table and tick boxes, the photo timeline, and Media with what is next">
</picture>
</p>

The Android app has the same pages. It also backs up the camera, keeps songs for when there is no connection, reminds you
of events and tasks, and takes what you share from other apps. Get the APK from the
[latest release](https://github.com/hrayki/arza/releases/latest).

## Your data

Arza is for one person. It runs as one container, or one binary with SQLite, and keeps everything in one data folder or in
an S3-compatible bucket. You can download everything at any time: a backup that Arza can import again, or a readable copy
with Markdown notes, an `.ics` calendar and your files under their own names.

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
