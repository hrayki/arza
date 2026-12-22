# Self-hosting

## Installing

### With Docker Compose

```sh
mkdir arza && cd arza
curl -fsSLO https://raw.githubusercontent.com/hrayki/arza/main/docker-compose.yml
docker compose up -d
```

Check the container logs (`docker compose logs arza`): on first start, Arza prints a one-time setup link to create your
account with a username and password. It starts with `ARZA_PUBLIC_URL` when set, otherwise `http://localhost:8080`;
open it through your reverse proxy if the server is elsewhere. Once the account exists, no further accounts can be
created.

### Without Docker

Build the single static binary (`pnpm build`), or download the signed `arza-linux-amd64` or `arza-linux-arm64` from
GitHub releases, and run `arza serve`. Outside the container image, Arza can't update itself. Data lives in
`./arza-data` by default and the server listens on `127.0.0.1:7700`. Install `ffmpeg`, `poppler-utils` (`pdftotext`,
`pdftoppm`, `pdfseparate`, `pdfunite`) and `libheif` when you want audio/video metadata and transforms, PDF search
indexing and page tools, and HEIC photo thumbnails.

## HTTPS

Phone access away from home and external MCP clients need HTTPS. Put Arza behind a reverse proxy such as Caddy:

```
{
	key_type p384
}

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

`key_type p384` gives your certificate a P-384 key instead of Caddy's default P-256, as Let's Encrypt now recommends; a
certificate already issued changes at its next renewal.

## Updating

The container image ships a small launcher around the `arza` binary. When a newer release is out, **Settings → Updates**
and the foot of the list beside every page show **Update to vX.Y.Z**, which downloads the release and installs it only
when both of its signatures, Ed25519 and ML-DSA-87, match the keys built into the image. The launcher first runs the new
version on a copy of your database, without access to your bucket. If it doesn't answer there or doesn't stop cleanly,
nothing is changed. Then it starts the new version with the real database, which takes no changes until the update is
final. If that fails, the version and database from before the update come back. **Settings → Updates** says why an
update failed.

Pulling a new image also updates Arza (`docker compose pull && docker compose up -d`). The launcher runs whichever is
newer, the image's binary or one installed from Settings.

## What security rests on

Passwords (Argon2id), two-factor codes, tokens and encrypted snapshots use only hashing and symmetric encryption.
Public-key cryptography appears in two places: HTTPS, which your reverse proxy provides, and updates, which install only
with both an Ed25519 and an ML-DSA-87 signature. Arza's own outgoing connections use post-quantum hybrid key exchange
wherever the other side offers it.

## Account CLI

Run commands inside the container with `docker compose exec arza arza-launcher …`, which uses the same binary as the
running server:

```sh
arza-launcher invite                         # print a one-time setup link (only when no account exists)
arza-launcher reset-password                 # print a one-time password reset link
arza-launcher token create NAME [read|write] # create an API/MCP bearer token (default write)
arza-launcher status                         # version, data folder, storage, item counts, snapshot count
```

With a [storage bucket](#backups-and-disk-less-hosts), the first three also work while no server runs: they save their
change to the bucket before they end. While another server uses the bucket they change nothing and say so; run them
where that server runs.

A password reset signs out every session; changing your password in Settings signs out every other one. **Settings →
Account → Signed in** lists them.

## Backups and disk-less hosts

With local disk storage, your entire server is `arza.db` and `files/` inside `ARZA_DATA_DIR`. Arza makes no automatic
snapshots on local disk: back up the data folder, or run `arza snapshot FILE` on a schedule, which makes a consistent
SQLite snapshot while the server is running.

When you configure an S3-compatible bucket (see
[configuration](configuration.md#storage-local-or-s3-compatible-bucket)), Arza stores files in the bucket and writes
`arza.db` snapshots to the same bucket shortly after changes and on shutdown, keeping the newest 24, one per hour for
two days and one per day for 30 days. On a disk-less host, a fresh container restores the latest snapshot on boot, and
an update installed from Settings is kept in the bucket too. Give the container at least a minute to stop so its last
snapshot uploads (the Compose file sets `stop_grace_period: 1m`; on Railway, set
`RAILWAY_DEPLOYMENT_DRAINING_SECONDS=60`). A server that is killed instead of stopped takes the changes since its last
snapshot with it when its disk goes too: up to 2 minutes of them.

One server uses a bucket at a time. During a redeploy the new one waits for the old one to hand over, so if your
platform keeps the old container until the new one passes a health check, don't point that check at `/healthz`. After a
server was killed, the next one waits until 90 seconds have passed since it last renewed its hold on the bucket.

Two things are kept instead of dropped, and Arza never deletes them:

- When a server can't reach the bucket for 90 seconds, another one may take over. The first one then stops and stores
  its database in the bucket under `set-aside/`, if it had changes that weren't saved.
- When the `arza.db` in the data folder isn't the one the bucket's newest snapshot came from, the server uses the
  snapshot and moves the file to `set-aside/` in the data folder. `arza restore` does the same with the database it
  replaces.

The log names the file each time. `arza restore` brings any of them back.

To restore, stop the server first; `arza restore` refuses to run while a server uses the data folder or the bucket. With
a bucket, the restored database becomes its newest snapshot, so the next server starts with it.

```sh
arza restore FILE           # a snapshot file, or a key in the bucket like snapshots/20261129T120000Z-auto-1a2b3c4d.db
arza restore -bucket        # the bucket's newest snapshot
```

With Compose: `docker compose stop arza && docker compose run --rm arza restore /data/FILE && docker compose up -d`.
For a disk-less host, stop it and run the image anywhere with the same storage settings:

```sh
docker run --rm --env-file .env ghcr.io/hrayki/arza restore snapshots/FILE
```

You can also export your whole library, files, trash and history included, as a zip from **Settings → Account → Import
and export** and import it into another server. Items it already has are skipped, and it tells you what it left out. The
account, sign-ins, tokens and connected apps are not in the zip.
