# Configuration

Arza needs no settings to run. Most settings live in **Settings** in the web app. Environment variables hold only what
the server needs before opening its database, or seed a new server on first start.

## Environment variables

| Setting | What it is |
| --- | --- |
| `ARZA_ADDR` | Listen address. Default `127.0.0.1:7700`, or `0.0.0.0:$PORT` when `PORT` is set (the Docker image sets `8080`). |
| `ARZA_PUBLIC_URL` | Public URL such as `https://arza.example.com`. Needed for phone access away from home and external MCP clients. Marks sign-in cookies secure when `https`. |
| `ARZA_DATA_DIR` | Directory holding `arza.db`, `opendata.db`, local `files/` and pre-migration snapshots. Default `./arza-data`; the Docker image uses `/data`. |
| `ARZA_CLIENT_IP_HEADER` | Only behind a reverse proxy that every request passes through (for example `X-Forwarded-For`). |
| `ARZA_ENV_FILE` | Path to a `.env` file. Default `./.env`. |
| `ARZA_LOG_FORMAT` | `text` for readable logs; JSON otherwise. |
| `ARZA_PUSH_RELAY` | `off` to disable wakeups to the official phone apps through `push.arza.app`. |
| `ARZA_ALLOW_PRIVATE_NETWORK` | Allow outbound requests to private network addresses (default `false`; enabled in `pnpm dev`). |

## Storage (local or S3-compatible bucket)

By default everything lives in `ARZA_DATA_DIR` (`arza.db`, `opendata.db` and `files/`). To keep files and database
snapshots in an S3-compatible bucket (Cloudflare R2, Backblaze B2, AWS S3, MinIO) — including on disk-less hosts — set
these either in Settings or in the environment:

| Setting | What it is |
| --- | --- |
| `ARZA_S3_ENDPOINT` | Bucket endpoint URL |
| `ARZA_S3_REGION` | Bucket region (default `auto`) |
| `ARZA_S3_BUCKET` | Bucket name |
| `ARZA_S3_ACCESS_KEY_ID` | Access key |
| `ARZA_S3_SECRET_ACCESS_KEY` | Secret key |
| `ARZA_SNAPSHOT_PASSPHRASE` | Optional passphrase encrypting database snapshots uploaded to the bucket |

## Launcher updates

When running inside the official container image, the launcher checks published GitHub releases and verifies release
signatures against the public key built into the image.

| Setting | What it is |
| --- | --- |
| `ARZA_RELEASES_URL` | Override the GitHub releases API endpoint. |
| `ARZA_AUTO_UPDATE` | Check for updates in the background (`false` by default; updates are triggered from Settings). |

## Catalogs and open data

No keys are needed.

- **Books:** Open Library
- **Movies and video games:** Wikipedia and Wikidata
- **TV shows:** TVmaze
- **Podcasts:** Apple Podcasts search and each show's RSS feed
- **Music metadata:** Embedded audio tags plus MusicBrainz
- **Articles:** Fetched directly from their URLs
- **Packaged foods:** Open Food Facts (barcode lookup)
- **Open data (`opendata.db`):** European Central Bank exchange rates and USDA plain foods, downloaded and refreshed by
  the server itself so lookups never leave your server.
