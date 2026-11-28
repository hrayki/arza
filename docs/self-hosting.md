# Self-hosting

## Installing

### With Docker Compose

```sh
mkdir arza && cd arza
curl -fsSLO https://raw.githubusercontent.com/hrayki/arza/main/docker-compose.yml
docker compose up -d
```

Check the container logs (`docker compose logs arza`): on first start, Arza prints a one-time invitation link to create
your account with a username and password. Once the account exists, no further accounts can be created.

### Without Docker

Build the single static binary (`pnpm build`) and run `arza serve`. Data lives in `./arza-data` by default and the server
listens on `127.0.0.1:7700`. Install `ffmpeg`, `poppler-utils` (`pdftotext`, `pdftoppm`) and `libheif` when you want
audio/video metadata, PDF search indexing and HEIC photo thumbnails.

## HTTPS

Phone access away from home and external MCP clients need HTTPS. Put Arza behind a reverse proxy such as Caddy:

```
arza.example.com {
	reverse_proxy localhost:8080
}
```

and set in `.env`:

```sh
ARZA_PUBLIC_URL=https://arza.example.com
ARZA_CLIENT_IP_HEADER=X-Forwarded-For
```

Only set `ARZA_CLIENT_IP_HEADER` when the container port is bound to `127.0.0.1` so clients cannot spoof their IP.

## Updating

The container image ships a small launcher around the `arza` binary. Open **Settings → Server** and click **Update** to
download the latest signed release. Before starting the new binary, the launcher snapshots `arza.db`; if the new
version fails its health check, it restores the snapshot and falls back to the previous binary automatically.

When a release requires a newer container image (for updated system tools), Settings tells you to pull the new image
(`docker compose pull && docker compose up -d`).

## Account CLI

Run commands inside the container with `docker compose exec arza …`:

```sh
arza invite                 # print a one-time setup link (only when no account exists)
arza reset-password         # print a one-time password reset link
arza token create NAME      # create an API/MCP bearer token
arza status                 # version, database size, last snapshot, connected computers
```

## Backups and disk-less hosts

With local disk storage, your entire server is `arza.db` and `files/` inside `ARZA_DATA_DIR`. `arza snapshot FILE`
creates a consistent SQLite snapshot while the server is running.

When you configure an S3-compatible bucket (see [configuration](configuration.md#storage-local-or-s3-compatible-bucket)),
Arza stores files in the bucket and writes `arza.db` snapshots to the same bucket shortly after changes and on shutdown,
keeping the newest 24, one per hour for two days and one per day for 30 days. On a disk-less host, a fresh container
restores the latest snapshot on boot, and an update installed from Settings is kept in the bucket too. Give the
container at least a minute to stop so its last snapshot uploads (the Compose file sets `stop_grace_period: 1m`; on
Railway, set `RAILWAY_DEPLOYMENT_DRAINING_SECONDS=60`). Run only one server at a time against a bucket. During a
redeploy the new one waits for the old one to hand over, so if your platform keeps the old container until the new one
passes a health check, don't point that check at `/healthz`.

To restore manually:

```sh
arza restore FILE           # restore a local snapshot into ARZA_DATA_DIR
arza restore -bucket        # restore the latest snapshot from the configured S3 bucket
```

You can also export all user data as a portable zip from **Settings → Data → Export** and import it into a fresh server.
