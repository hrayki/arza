# Architecture

How Arza is put together, and why. [Development](development.md) covers running it locally,
[configuration](configuration.md) lists settings, and [self-hosting](self-hosting.md) covers deployment.

## The pieces

- **The server (`apps/api`, Go):** One static binary (`CGO_ENABLED=0`) holding the HTTP API, the embedded web app, the
  MCP server, background jobs (reminders, periodic show and podcast episode refreshes, reading new files, and a cleanup)
  and the CLI (`serve`, `invite`, `reset-password`, `token`, `snapshot`, `restore`, `status`, `openapi`, `version`).
  Only one `arza serve` runs per data directory: it holds a lock on `arza.lock` there, and `arza restore` refuses to run
  while it does. The file says whether the server is starting, serving or stopping. Commands that change the database
  beside a server do so only while it serves, because it still saves what they change. Unless `TMPDIR` is set, temporary
  files go to `tmp/` in the data directory, which every start empties.
- **SQLite:** Pure-Go SQLite in WAL mode. `arza.db` holds all user data and full-text search indexes (FTS5 with Porter
  stemming and trigram matching).
- **Storage:** One storage configuration covers both files and database durability:
  - **Local disk (default):** `arza.db` and `files/` live in the data directory.
  - **Remote S3-compatible bucket:** Files live in the bucket, and `arza.db` runs on local (or ephemeral) disk while
    replicating snapshots to the same bucket: about 30 seconds after changes settle, at most 2 minutes behind (noting
    when a session or token was last used doesn't count as a change), and once more on shutdown. Changes by another
    process, such as `arza token create`, count too.
    - **The lease**, `snapshots/lease.json`, keeps the bucket to one server. It names the server that holds the bucket
      and the newest snapshot, and it changes only when it is still the one last read (`If-Match`). So a snapshot counts
      only once the lease names it, and a server that lost the bucket can't change what the next one starts with. A new
      server answers 503 until the previous one has saved its last snapshot and let go, or hasn't renewed the lease for
      90 seconds by the bucket's own clock. A lease that can't be read stops the start.
    - **`bucket.json`** in the data folder names the snapshots its `arza.db` was saved as or restored from. When the
      bucket's newest isn't among them, the file is older than the bucket or a stranger to it, so the server sets it
      aside and uses the snapshot.
- **The apps:**
  - **Web (`apps/web`, React):** Built into the server binary.
  - **Android (`apps/android`, Kotlin/Compose):** Native companion client with the web's main pages, camera backup,
    sharing into Arza, reminders, and music that plays without a connection. A note and an article are drawn by the
    web's own editor and reader in [a page inside the app](#the-editor-page-on-android).
- **The launcher image:** The container image ships a small launcher alongside runtime tools (`ffmpeg`, `poppler`,
  `libheif`). The server asks for an update by ending with exit code 42; what the two share is in `internal/updater`.
  - **An update** is downloaded from a published GitHub release, checked, and started on a copy of `arza.db` in a
    temporary folder, on a free local port and without the bucket's settings. Then it starts for real, with
    `ARZA_FIRST_START` set: it takes the bucket, upgrades the database and answers `/healthz` with `"ready":true`, but
    it takes no requests and saves nothing to the bucket until the launcher says `go ahead` on its standard input.
  - **Before it says so,** the launcher names the update in the bucket's `server-binary/*.json` and renames
    `bin/pending.json` to `bin/installed.json`. If any step fails or the launcher is killed, `arza.db` and
    `bucket.json` come back from `bin/before-update/` and the previous version runs. Nobody's change can be lost,
    because none was taken, and the bucket never goes back to an older snapshot. The launcher holds `arza.lock` the
    whole time and hands it to the new server, so no command can change the database in between.
  - **The newest version wins:** at every start the launcher compares the image's binary, the installed update and the
    one the bucket names, runs the newest, and stores a newer installed one in the bucket. So a fresh disk can always
    open the newest snapshot. When a server ends with an error, the launcher looks in the bucket again, because another
    server may have updated in the meantime.
  - **Signatures:** it runs an updated binary only when its Ed25519 and ML-DSA-87 signatures both match the keys built
    into the image, checked on download, when read back from the bucket and on every start, so the update path holds as
    long as either signature scheme does. ML-DSA-87 signs the whole file, so a check holds one copy of the binary in
    memory. Snapshots and downloads go through files.
  - It stops the server with SIGTERM so the last snapshot can upload.
- **Outside services:** All optional and key-free where possible. Open catalogs (Open Library, Wikipedia/Wikidata,
  TVmaze, Apple Podcasts) are queried on demand. Phone wakeups use the push relay unless
  `ARZA_PUSH_RELAY=off`. The server sends the relay only the phone's Firebase installation ID and whether something is
  new or was read; the app then fetches its notifications from its own server. Devices whose session was signed out or
  expired are skipped and removed, as is any the relay reports gone.

## Inside the server

All business logic lives in `internal/service`. The HTTP API (`internal/httpapi`), MCP server (`internal/mcpserver`),
and background workers call into it so validation, activity logging and undo behave identically everywhere.

- **Single-user model:** A server belongs to one owner account (username and password, created via a first-run setup
  link or `arza invite`). Sessions authenticate the web and Android apps; OAuth (with a rate-limited `/oauth/register`)
  and bearer tokens authenticate MCP clients and API callers; `/mcp` takes only those tokens, never a session, and each
  request acts as the token it carries, whichever token opened its MCP session. Tokens reach the library only: account
  settings, tokens, sessions, push devices, live updates, export, import and updates need a signed-in session. Over MCP,
  an AI client can check for an update, and install one only while the owner has **AI clients can install updates** on;
  no AI client can change that setting or undo the owner's change to it. Sign-in is rate-limited per address. A
  two-factor or recovery code signs in once, five wrong codes end that sign-in, and so does a new password.
- **Who may see and change what:** Items, files and folders can be locked, which hides them and everything inside them
  from AI clients (every token). A track is hidden with its file. For an AI client a locked item answers exactly like
  one that doesn't exist: in lists, counts, search, links, series, playlists, the schedule, photos, files, the trash,
  Recent activity and errors. What was logged while an item was locked stays hidden after it is unlocked. A lock changes
  nothing for you: the web and Android apps show and keep a locked item like any other.
  - `internal/service/access` is the only way from `service` to the database: `View` reads as the caller, `Change`
    writes as the caller in one transaction, `Owner` refuses everyone but the owner, `Console` is for the command line
    and refuses anyone signed in, and `Server` is for sign-in and background work. The queries they hand out know who
    is asking and leave out what that caller can't see, so a check and the change it guards share a transaction.
  - When an AI client's delete, restore or undo would take something locked along, all of it is refused and nothing
    changes.
  - Changing a series or playlist, or undoing a change to one, keeps the members its changer can't see (trashed ones,
    and locked ones for an AI) in their place.
  - An AI client that adds something the owner already has and locked (a catalog title, an artist, a series) gets a
    second one of its own, because "not added" would give the locked one away.
  - An item restored after its folder is gone comes back at the top level, and stays locked if that folder was locked.
  - Links that the owner wrote into an open note are part of its text, so an AI client reads them even when they point
    at a locked item.
- **Typed library:** `internal/domain/items.go` describes every type of item once. The checks on each write, the HTTP
  API's description, the types of the web and Android apps and the MCP tools' schemas are made from it, so a field that
  is renamed there breaks the build of whatever still uses the old name (see [Adding a
  property](development.md#adding-a-property-a-detail-or-a-type)). In the database, properties and details are JSON, and
  a field this version doesn't know stays when the item is changed. Items can link to each other (`arza:<id>`) and to
  stored files (for example, an EPUB linked to a book or a mod archive linked to a game). Same-type media titles can be
  grouped into ordered series (`in_series` relations with position and optional volume label, optionally collapsed on
  the shelf). The server decides Up next for every client: in a started series only the first member underway (or else
  the first one not done) shows, as its next episode or as the title to start; the members behind it don't. A title in
  progress that is in no series shows too, and one in several series shows once. Adding a catalog title whose source
  names its series files it there in volume order: under the series that already holds its siblings or has the same
  name, or in a new series once two of its titles are in the library. Marking an episode also sets its show's status, in
  the same change: none watched is want, all aired ones watched is done, anything between is in progress. A stopped show
  stays stopped until another episode is watched.
- **Home:** `GET /api/v1/home` answers everything the page shows, so it is drawn after one request: the schedule of
  today and the week after it, overdue tasks, the first of Up next, unread articles, the last notes and files (photos,
  videos and songs have their own pages), and the photos of this day in earlier years. The apps work out from it what is
  now, next, late and over (`features/home/day.ts`, `ui/DayPlan.kt`), so that stays right as the hours pass, and ask
  again when the day changes.
- **A day:** `GET /api/v1/days/{date}` answers what was planned, done, finished, written and photographed on one day. A
  title has the day it was finished (`finished_on`), set when its status becomes done. The upgrade from 0.5.0 takes it
  from Recent activity.
- **Notes and articles:** `/api/v1/notes` lists notes with their first words, without the Markdown signs
  (`domain/excerpt.go`). An article keeps how far it was read (`read_to`, in percent), so every device goes on there. A
  place that couldn't be saved gives way to one from another device. What was highlighted is the quotes in the words
  kept with the article, and `/api/v1/articles/highlights` lists them all. A saved article's title is kept without the
  name of its site.
- **Activity and undo:** Every mutation, including links, playlist and series changes, and settings, is recorded in
  `activity` with its actor (you, an MCP client, an import) so it can be inspected on Recent activity and undone. An
  address an AI client chose, for a file or an article, is recorded before the server asks for it, so you see where it
  went even when that failed; only you see those entries. When you change only an item's title or text within 10 minutes
  of the last such change, that entry is renewed, and undoing it goes back to before the first. Every change by an AI
  client is its own entry. Each entry's `changed` says which parts changed, from what to what, and the apps put that in
  words. An undo takes back only what that change changed, so what was edited later stays. It is recorded too and can be
  undone. Deletes move items to the trash first; deleting a folder takes everything inside it along, and undo or
  restoring it brings it all back. The answer to a delete says how many items were inside. Adding a catalog title that
  is in the trash restores it. Items stay in the trash for 30 days, then they and their files are deleted for good. A
  show or podcast keeps a note of its episodes that were deleted for good, so a refresh doesn't bring them back.
- **Nothing half-written:** New content is stored first, then the row that names it is committed, and only then is the
  old content deleted. A crash or an error in between leaves the old file or the new one, and at most a stored file that
  no row names. An upload remembers the file it became, so finishing it again, after a lost answer, gives the same file.
  A cleanup runs a minute after the start and every six hours. It empties old trash and drops expired uploads, sessions,
  sign-in links and notifications older than 90 days. It deletes a stored file that no row names only 30 days after it
  first found it, in case an older snapshot that still names it is restored. It also compares the search index with the
  items and rebuilds what differs.
- **Time:** Times are stored in UTC. What is on a screen goes by that device's clock: both apps send their zone as `tz`
  with home, the schedule, a day and tasks, and the answer's days, today and overdue are in it. Reminders, AI clients,
  Up next, the day something was finished and the calendar file go by the owner's time zone from Settings, and so does an
  answer to a request without `tz`. The first browser that signs in sets it, and until then it is UTC. An event that
  repeats keeps its time on the owner's clock, also across a clock change, so a device elsewhere shows the moment the
  reminder comes. A photo's time is what the camera's clock showed, read in the owner's zone. Its month, its day and its
  time are in that zone on every device.
- **Reminders:** Once a minute the server looks for tasks that are due and for events, every occurrence of a repeating
  one, whose reminder is due (`internal/service/reminders.go`). An all-day event counts as starting at 09:00. Each
  notification keeps the day, time and distance it was for, so nothing is sent twice, while an event that is moved or
  gets another reminder reminds again. When the server was off, a task still reminds within 24 hours and an event until
  15 minutes after its start, or an all-day one until its day ends. A reminder more than 10 minutes late isn't sent when
  the item was written after it was due.
- **Lists:** `/api/v1/files`, `/api/v1/tasks` and `/api/v1/music/songs` answer one page (`limit`, `offset`) in the
  order asked for, with the total of all that match, so a client asks only for the rows it shows. Names sort by Unicode
  collation, ignoring case. Photos come by month: `/api/v1/photos/months` counts them, so a client knows how long the
  whole page is, and then asks for the months it shows.
- **Music:** A song is a track whose file is in the Music folder or a folder inside it. When its track is made, it joins
  the album with the same title by the same artist: its `album_artist` tag, or else its `artist`. A song without
  `album_artist` also joins another artist's album in two cases: it lies in the same folder as one of that album's songs
  and no song there has its disc and track number, or both files say they are part of a compilation. The upgrade from
  0.5.0 splits albums that were merged by title alone, only where tags or clashing track numbers make it certain, and
  leaves albums you edited alone. A locked or trashed album or artist is left off its songs.
- **Search and files:** In the background, readable documents (`pdf`, `docx`, `epub`, `txt`, `md`) are indexed into FTS5
  for search. The words are no field of the item: a client reads them a part at a time from `/api/v1/files/{id}/text`,
  and a CSV or TSV file's rows from `/api/v1/files/{id}/table`. When reading a file fails for a passing reason, such as
  a bucket that doesn't answer, it is tried again after a minute, ten minutes, an hour, six hours and a day, then left
  alone. A file that can't be read is left alone at once. Search also indexes the people and makers in an item's catalog
  data (authors, developers, publishers, network), a track's artist and album and the names of the series it belongs to,
  and ranks an exact title first (a web address finds the article saved from it), then title, people and body matches.
  When nothing matches, it retries with trigrams so a typo still finds a title or a name. Over MCP, an AI reads a file's
  text on demand with `read_file`, or a CSV or TSV file's rows. Built-in MCP file tools (`create_file`, which also
  copies and zips, `fetch_file`, which saves from a URL, `inspect_file`, `pdf_render_pages`, `pdf_extract_pages`,
  `pdf_merge`, `image_transform`, `archive_extract`, `media_transform`) operate on library files in temp directories
  using pure Go plus `poppler-utils` and `ffmpeg`, always writing new files so originals are never modified. The one
  exception is `edit_body` on a text file: each edit stores the new content under a new key and keeps the last 10
  versions, so it can be undone. `download_link` and `upload_link` give an AI a one-time URL, valid 10 minutes, that
  downloads a file or uploads one into a folder, for working on it in the AI's own sandbox. Only its hash is stored, it
  stops working when the token that made it expires or is revoked, it can't be made for a locked file or folder (uploads
  need a token that may make changes), and making and using it both show in Recent activity. Images get thumbnails, EXIF
  orientation/dates, and perceptual dHashes for duplicate review, made when the file is read, not when the duplicates
  are asked for. Rotating a photo stores the turned pictures under new keys, changes its version and keeps the uploaded
  photo, which turning it back restores. Stored files are served with a sandboxing CSP, and anything other than images,
  audio, video, PDF and plain text downloads instead of opening.
- **Export and import:** An export is one zip with the library as it was at one moment.
  - **It holds** every item, the trash and locked items included, with links, catalog ids, covers, saved articles, the
    text and earlier versions of files, listens, notifications, Recent activity and the settings. Notifications say what
    they reminded of, so an import doesn't remind again. Files it couldn't read are listed in `MISSING.txt`.
  - **It leaves out** the account, sessions, tokens, connected apps, phones, file links and unfinished uploads, because
    they belong to one server.
  - **Import** checks everything as any other write is checked, drops only what is wrong and answers how much and why.
    Items the server already has are skipped. It reads exports of 0.4.0 and later.
  - **The readable archive** (`?format=readable`) has Markdown notes, an `.ics` calendar with the events' reminders and
    files under their real names. It can't be imported.
- **What a browser may do:** Every answer carries a Content-Security-Policy, and only the web app's own page gets one
  that lets anything run (`internal/httpapi/headers.go`): scripts, requests, fonts and frames from this server only, and
  images from any HTTPS address because notes, articles and catalog covers show them. A note's picture on another site
  is only fetched when you ask, because that tells the site. Inline styles are allowed because the editor and dialogs
  add them. No other site can frame Arza; Arza itself frames only a stored PDF. With an `https://` `ARZA_PUBLIC_URL` on
  the default port, answers to that name also tell the browser to use HTTPS only for a year.
- **Live updates:** Changes publish through an in-process hub (`internal/live`) and stream over SSE to the owner's open
  web pages and to the Android app while it is on screen. A stream closes as soon as its session is signed out, revoked
  or expired. Each event names the item, its version and the parts that changed. The apps refresh only what shows those
  parts and skip a version they saved themselves. After a lost connection they refresh everything that is shown. On the
  web, a reminder of a task or an event appears as a toast and under the bell.
- **Speed:** Scripts, styles and fonts carry a hash in their name, so the server sends them compressed and browsers keep
  them for good; the page itself is revalidated on every visit. API answers are gzipped. Browsers also keep a file's
  content, thumbnail and preview when the address carries the item's version (`?v=`), and check again each time when it
  doesn't. The web app loads a page's code when you point at, focus or touch a link to it, the editor when a note opens,
  KaTeX when a note has maths, and search and the player once the first page is drawn. It draws only the part of a long
  list that is on screen. It keeps what its main pages showed in the browser for a week (the first page of a long list,
  never a file's text) and draws that first, as out of date until it has refreshed, then asks the server whether the
  session still stands. Android keeps Home, the first page of its main screens, and the notes and articles you
  opened on the phone in the same way (`data/Answers.kt`). What you save goes into that copy too, so without a connection
  a note is as you left it.
- **Saving what you type:** Every editor saves through `apps/web/src/lib/edits.ts` on the web and `data/Edits.kt` on
  Android, which follow the same rules: a note, a title, a task, a book's page, an article's highlights.
  - It saves 600 ms after the last key, or 5 seconds after the first, one save at a time. Newer words wait for the save
    that runs and go next.
  - A save that fails for a passing reason is tried again after 2 seconds, then after twice as long, up to 30 seconds,
    and at once when the connection is back. One the server refuses waits for the next change or for you.
  - When the item changed elsewhere, your change is put on top of the new version. It asks only when both changed the
    same title or text: keep mine, or use theirs.
  - Unsaved words are kept in the browser, one copy per tab, until the server has them. An open tab takes over what a
    closed one left, and the next visit sends the rest, whichever page it opens. Android keeps them on the phone, and a
    background job sends them once there is a connection, even when the app is closed.
  - A new task, note or folder is saved the same way. The app chooses its id, so asking again never makes it twice.
  - How far an article is read is saved the same way, but another device's place wins over one that couldn't be saved. An
    open article goes to that place too, until you scroll it yourself.
  - An event is saved when you press Create or Save. Until then its form is kept in the browser or on the phone, and the
    calendar offers it again after a reload or a restart.
- **Signing out** saves what is unsaved, then erases everything the browser holds except the theme: cached pages,
  unsaved words and view settings. When words can't be saved within 4 seconds, or an event's form was never saved, it
  asks first and offers them as a download. When the server ends the session, the browser is erased the same way, and
  unsaved words stay only in the open page, which offers to save them after you sign in again. Other tabs follow.
  - Android erases everything of the account too: what its screens showed, uploads, what camera backup knows,
    downloaded music, plays that weren't sent and notifications. It signs out even when the server can't be reached. When the server ends the
    session, unsaved words and plays stay on the phone. The sign-in screen names the words, and all of it is saved after
    you sign in to the same server.
- **Uploads from the phone** go in parts (`upload/Sender.kt`), read straight from the original. The app keeps which
  parts arrived, so an upload goes on after a lost connection, a killed app or a restart. A shared file the app may only
  read while it is open is copied first.
- **Camera backup** (`backup/Backup.kt`) sends the photos and videos in the phone's camera folder, or every one it is
  allowed to see when Android limits it to some. It keeps a list of what the server has. The first time, and whenever
  Android lets it see more or fewer, it looks for the phone's photos in the library and the trash by name and size, or
  name and time taken, so none is sent twice. A new photo starts it, and it looks again every 6 hours.
- **Music on the phone:** the app keeps the list of songs (`music/MusicStore.kt`) and the files of those you keep. The
  player reads a kept file and asks the server for any other. "Play next" and shuffle change the order in the player's
  own service (`music/QueuePlayer.kt`), so the notification, a car and the app all see the same one. A play is written
  down on the phone with its own id and the time it was heard, and sent when there is a connection, oldest first, even
  when the app is closed (`music/Listens.kt`). The server counts an id once, at that time. A play of a song that is gone
  is dropped.
- **Photos on the phone** are asked for a month at a time, as on the web (`ui/PhotoMonths.kt`). `/api/v1/photos/months`
  says how long the page is, so a jump to another year asks only for the months it lands on. The viewer uses the same
  months, so it goes through all photos.
- **A file on the phone:** a PDF is fetched whole and drawn by Android's `PdfRenderer`. What was fetched to be shown,
  opened or shared stays in the app's cache, at most 300 MB (`data/Fetched.kt`). It goes by the key of the content, which
  changes only when the content does, so a file can be renamed or moved while it is open.
- **The installed web app** keeps `"id": "/today"` in its manifest although it opens `/`: browsers know an installed app
  by its id, and `/today` was the first start page.
- **MCP surface:** Tools are designed to stay compact and clear for external AI clients — all tools are listed directly
  (no catch-all or deferred tool loaders), each does one kind of thing so an AI app can allow it or ask about it on its
  own, server instructions guide schema and editing habits, and pinned notes are exposed via the `arza://context`
  resource. Answers are compact JSON: list and search tools return short rows unless asked for detail, and write tools
  confirm what changed. No answer is larger than 30 KB (200 KB for what a view reads): lists, links, long bodies and
  files come in parts, and an answer that was cut says so and where to go on. Adding titles (25), updating items (100)
  and editing a series or playlist (1,000) work on several at once, up to that many. Every outbound fetch to a
  user-influenced URL goes through `internal/netguard`, which blocks private addresses, and a read-only token can't
  start one: articles are only added by their address, never searched for. Two tools also carry MCP Apps views (`ui://`
  HTML resources an Apps host shows in the chat): `search_catalog` shows the title picker, which adds through
  `add_title`, and `view_series` shows the series order view, which reads members through the app-only `series_members`
  and saves through `set_series`. The views are plain JavaScript and CSS in `internal/mcpserver/views`, put together
  into one HTML page each at startup; they can do only what the client's token can, never reach the server themselves,
  and get cached covers as small data URLs in tool results so no credential is put in a URL; catalog covers load from
  the catalogs' image hosts, which the views declare in their CSP. Hosts that don't declare the Apps extension see
  neither the app-only tool nor the `ui://` resources, and get no view data in answers.

## The editor page on Android

The Android app shows a note or an article in a WebView, so there is one editor and one reader for both apps. Its code is
in `apps/web/src/android`, on top of `features/editor` and `features/library/article-text.ts`, and has no React in it.
Gradle builds it into every APK ([development.md](development.md)). The app's side is in `page/`.

- **What the page may do:** nothing but draw, and talk to the app.
  - It has its own `https` address that exists only inside the app. `PageAssets` answers every request: the page's own
    files, the app's fonts, a picture of the library by its id, and an outside picture by its address. Everything else is
    refused, and `blockNetworkLoads` keeps the WebView off the network. The app fetches the pictures, so the page never
    holds the session or the server's address.
  - Its content security policy allows only its own scripts, styles and pictures: no frames, no forms, no connections.
  - It can't be sent anywhere else. A link goes to the app, which opens an item here and `http`, `https`, `mailto` and
    `tel` addresses in another app.
  - Files, content providers, location, storage and new windows are off.
  - An article's HTML is cleaned by the server. If something got through, the policy still refuses to run it.
- **How they talk:** through `addWebMessageListener`, which answers only the page's own address, in messages both sides
  list (`src/android/messages.ts`, `page/Messages.kt`). A WebView older than Chrome 111 can't run it. Then, and when a
  note can't be drawn, the app asks you to update it.
- **The app owns the words.** Each change goes to the app with a number, and `data/Edits.kt` keeps and saves it like any
  other. The app says which number it has. When the note changed elsewhere it sends the new text, and the page puts what
  the app hasn't had yet on top of it (`agreed.ts`, `PageWords.kt`). So when Android ends the page's process, the app
  opens a new one with the same words at the same place.
- **A page is ready before you need one.** One is made while the app is idle and used for the next note. It is thrown
  away when the app leaves the screen or memory is short.
- **A picture or file you add** is uploaded by the app like any other upload, and goes on when you leave the note. The
  page only shows what the app's list of uploads says (`page/PageFiles.kt`). The link is written where you put it, or at
  the end when the note is closed by then, in the order you picked the files (`page/Attachments.kt`). A file that failed
  or was stopped says so in the note until you try it again or leave it out.
- **Nothing is wider than the screen** (`main` in `page.css` clips it). CodeMirror measures letters in a very wide line,
  and Android would zoom out to fit it for a moment and lose your place.
- **`EDIT_CONTEXT` is off.** CodeMirror can use Chrome's EditContext, which still has open bugs with Android keyboards
  (jumping when you tap, words doubled while composing), so the page types into an ordinary editable element.

## Tests

Tests focus on failures that corrupt or lose data, leak it, or only appear in deployment: stored file handling,
full-text search and document indexing, export/import round-trips, backup/restore, schema upgrades, locks and
permissions, and what reminds when. The web's tests cover saving over a slow, failing and changing server, an event's
unsaved form, dates and repeating events, the day changing at midnight, what an action on Home shows when the server
refuses it, reading a typed task, the series shelf, what stays in the browser, what a live update refreshes, that a
note's text never changes because it is drawn, and the MCP views inside a host. Android's cover the same saving, also in
random sessions with failures and a killed app, words on their way between the editor's page and the app when the page
dies or the note changes elsewhere, the place an article was read to, uploads that break off, which photos are still to
back up, what is kept of the screens and erased, what a live update refreshes, where Back leads, the order of songs on an
album, with shuffle and "Play next", plays that wait for a connection, how photos are laid out, which photo the viewer is
at while others load and go, and reading the server's answers.
