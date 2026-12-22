# Configuration

Arza needs no settings to run. Most settings live in **Settings** in the web app. Environment variables hold only what
the server needs before opening its database, or seed a new server on first start. A value Arza can't use stops the
start with a message that names it, and the log lists `ARZA_` variables that aren't settings.

## Environment variables

| Setting | What it is |
| --- | --- |
| `ARZA_ADDR` | Listen address. Default `127.0.0.1:7700`, or `0.0.0.0:$PORT` when `PORT` is set. The Docker image sets `ARZA_ADDR=0.0.0.0:8080`. |
| `ARZA_PUBLIC_URL` | Public URL such as `https://arza.example.com`. Needed for phone access away from home, external MCP clients and the one-time file links AI clients ask for. With `https`, sign-in cookies are marked secure and browsers are told to use HTTPS only. |
| `ARZA_DATA_DIR` | Directory holding `arza.db`, local `files/`, `snapshots/`, replaced databases in `set-aside/` and installed updates in `bin/`. Only the server's user can read what it creates there. Only one server runs per directory. Default `./arza-data`; the Docker image uses `/data`. |
| `ARZA_CLIENT_IP_HEADER` | Only behind a reverse proxy that every request passes through (for example `X-Forwarded-For`). |
| `ARZA_ENV_FILE` | Path to a `.env` file, which has to exist. Default `./.env`, if there is one. |
| `ARZA_LOG_FORMAT` | `text` for readable logs; JSON otherwise. |
| `ARZA_PUSH_RELAY` | Push relay URL (default `https://push.arza.app`), or `off`. For each wakeup the relay gets the phone's push ID and whether something is new or was read, nothing else. |
| `ARZA_ALLOW_PRIVATE_NETWORK` | Allow outbound requests to private network addresses (default `false`; enabled in `pnpm dev`). |

## Storage (local or S3-compatible bucket)

By default everything lives in `ARZA_DATA_DIR` (`arza.db` and `files/`). To keep files and database snapshots in an
S3-compatible bucket (Cloudflare R2, Backblaze B2, AWS S3, MinIO) — including on disk-less hosts — set these in the
environment (or `.env`). Bucket, access key and secret key go together: with only some of them, Arza doesn't start.

| Setting | What it is |
| --- | --- |
| `ARZA_S3_ENDPOINT` | Bucket endpoint URL (leave empty for AWS S3) |
| `ARZA_S3_REGION` | Bucket region (default `auto`) |
| `ARZA_S3_BUCKET` | Bucket name |
| `ARZA_S3_ACCESS_KEY_ID` | Access key |
| `ARZA_S3_SECRET_ACCESS_KEY` | Secret key |
| `ARZA_SNAPSHOT_PASSPHRASE` | Optional passphrase encrypting database snapshots uploaded to the bucket, and `arza snapshot` without a FILE. Encrypted snapshots can't be restored without it. Making or restoring one takes 256 MB of memory for the key, whatever the size of the database. |

Arza uses conditional writes (`If-Match` and `If-None-Match`) to make sure that only one server holds a bucket.
Cloudflare R2, AWS S3 and MinIO support them. Backblaze B2 doesn't: Arza works with it and logs a warning, because two
servers started in the same second could both use the bucket.

## Launcher updates

When you open **Settings → Updates**, the server asks GitHub's releases API for the latest release (at most every 10
minutes unless you press **Check for updates**) and offers only a newer version. In the official container image,
**Update** has the launcher download the release binary and its two signatures (Ed25519 and ML-DSA-87), check both
against the public keys built into the image, refuse a release that isn't newer than the one running, test it on a copy
of the database, and restart into it. AI clients can check for updates too, and install one only while **AI clients can
install updates** is on in **Settings → Updates**.

| Setting | What it is |
| --- | --- |
| `ARZA_RELEASES_URL` | Override the GitHub releases API endpoint. |

## What a server connects to

Arza sends nothing anywhere except the requests below, each with the user agent `Arza/<version>
(+https://github.com/hrayki/arza)`. Requests to addresses you supply can't reach private networks unless
`ARZA_ALLOW_PRIVATE_NETWORK` is set. No keys are needed.

- **Catalogs, when you search or add a title:** Open Library (books), Wikipedia and Wikidata (movies and games), TVmaze
  (shows), Apple Podcasts search and each podcast's own RSS feed. They see what you searched for. Cover art comes from
  those services' image hosts, or Steam's for games; it's downloaded once and kept with your files.
- **Articles:** the page at a URL you save.
- **Files from a URL:** the address an AI client asks to save a file from, up to 100 MB within 2 minutes.
- **Updates:** GitHub, as described under Launcher updates.
- **Phone wakeups:** the push relay, as described for `ARZA_PUSH_RELAY`.
- **Your storage bucket,** when configured.

Music metadata is read from the files' own tags.
