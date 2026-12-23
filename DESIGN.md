# Design

How Arza's apps are laid out, so every page is built the same way. The web app and the Android app both follow it, except
where Android has its own way: the bar at the bottom, menus, sheets, sharing, date and time pickers. The phone app does
less than the web: finding duplicate photos and changing a password, for example, are only on the web. The look itself
(paper and ink, the two typefaces, the fresco's colours) is in `apps/web/src/tokens.css`. Android has the same colours in
`ui/Theme.kt`, and a test compares the two.

## What every page keeps to

- **One question.** A page answers one question and opens with the answer. [Each page](#each-page) lists them.
- **Do it where you see it.** What is shown can be ticked, moved, played or marked there. A link is only for reading
  more.
- **Say it once.** No number, name or button is on a page twice. A page with nothing in it shows its button in the
  middle, and the header leaves it out (`Teach` with `act`).
- **Nothing hidden.** What a page can do is a button on it or a line in a "…" menu, never only a gesture or a key. A
  row's "…" shows on hover with a mouse and always on a touch screen.
- **Nothing cut.** A count, a date and a time are never shortened to "…". Chips stay on one line and fade at the edge
  where more follow (`Sideways`). A serif name on one line keeps room for its g and y.
- **Nothing moves that you didn't move.** What loads has its size from the start, and what you ticked stays in its row.
- **Back undoes the last step.** The back button closes a dialog, a viewer, a sheet or the player before it leaves the
  page. Opening one adds a step to the history and closing it takes the step back; the shared pieces do that
  themselves (`lib/layers.ts`). A page comes back at the place it was left at.

## The frame

- On a wide screen, a list sits beside the page: Home, Calendar, Notes, Articles, Media, Music, Files and Photos, with
  Settings and Recent activity at its foot. Every page is in it, one click from anywhere. Each row is an icon in its
  thing's colour and a name. The list folds to icons, and stays folded below 1024 px.
- Things browsed with the same question share one page with tabs: movies, shows, books, games and podcasts are the
  tabs of Media, and All shows them together.
- On a phone, on the web and in the Android app, the bar at the bottom holds Home, Notes, Photos, Media and Music. The
  top bar names the page, and tapping the name opens a sheet of every page. It also holds +, search and the reminders;
  nothing floats over a page. Tapping the page you are on goes to its top. On the web, a sideways swipe moves between a
  page's tabs.
- **+ on a phone** opens a sheet: first what this page adds ("Upload photos", "New playlist"), then everything else.
  A page says what it adds once, as its `acts` (`Adds` on Android), and both the header's buttons and the sheet come from
  that.
- A thing's own page (a note, a book, an album, a file) has only its own bar on a phone: back, what can be done with it,
  search. Folders and photo albums keep the page's bar, because you still add to them.
- On Android, Back returns the way you came, and to Home before it leaves the app (`ui/Screens.kt`). Swiping back shows
  the page underneath before you let go. From 600 dp wide, the bar at the bottom becomes a rail at the side.
- A new page goes in `components/places.tsx`, and in `ui/Places.kt` for Android. That one list feeds the list beside the
  page, the phone's sheet, search and the keyboard sheet.

## A page

Every page but Home starts with `PageHeader` from `components/page.tsx`: its title in the serif, its views as tabs
beside it, what it adds on the right with the main button last, and a rule beneath. On a phone the top bar already names
the page, so the header shows only the tabs.

Then, if the page needs it, one `PageTools` row: what shapes the list on the left (`FilterChips`, or a `Stepper` for a
month, a week or a day), how it is sorted and laid out on the right. On a phone sorting is one icon in that row.

There are two levels of heading, and no others:

- `SectionTitle`, serif at 20 px, for a part of a page. It may have a count or a note beside it, and a link to its page.
- A muted label at 13 px for a day inside a list.

A tile (a poster, an album, a playlist) is its picture, its name and one muted line of facts. Something with no picture
gets one made: a cover from its title, in the colour its name picks; a folder in its kind's colour; a file with its
extension.

## Each page

| Page | Its question | What answers it |
| --- | --- | --- |
| Home | What now? | The day, then what is overdue, coming up, up next, to read, notes, files, on this day |
| Calendar | What is when? | Month, Week and Day of the same things, and Tasks by when they are due |
| Notes | What did I write? | A field that starts a note, the pinned ones, then the last changed with their first words |
| Articles | What do I read next? | The ones begun, with the minutes left, then the ones for later; Read, by year; Highlights |
| Media | What do I go on with? | Up next as cards that can be marked there, then the shelf |
| A title | What is my next step? | The next episode or the page you are on, before everything about it |
| A series | How far am I? | How many are done, and its members in order |
| Music | What do I play? | Play and Shuffle, then the songs with their plays and length |
| Files | Where is it? | The folders, the files, and a field that also finds words inside them |
| A file | What is in it? | The file itself: a table, a PDF, text, a picture, sound or video, never only its name |
| Photos | When was it? | This day in other years, then every photo by month in rows, with the years down the side |
| Recent activity | What changed, and who did it? | One row for each thing and day with what changed in words, and Undo |
| Settings | Where do I change it? | Every setting on one page, under five headings, with a field that finds one |

### Home

- Nothing on it is only a link when it could be done in place.
- It opens with the weekday, in the big size (`Masthead`). The parts are always in the same order. A part with nothing in
  it isn't shown, and each heading opens its page. On a wide page they are in two columns: the day on the left, media and
  files on the right, and the notes in whichever column is shorter.
- The day is one list by time, all-day first. Now and next stand out, on two lines at most. What is over is muted, and
  what is late has its time in vermilion. A day shows 20 lines and 5 overdue tasks, then "Show more".
- While the page is open, a task of today that is ticked keeps its row and Up next keeps its order, so nothing moves
  under a finger.
- What you do shows at once, offers Undo, and is put back with the reason when the server refuses (`useAct`, `Acts` on
  Android).
- A new library's Home is a welcome with ways to begin. It goes away by itself once there is something to show.

### Calendar

- An event is a dot or a blue block, a task has its tick box. All-day things that last several days are one bar.
  An event over midnight stays in the week's hours, on both days. The sign of a repeat is in the week and the event's
  dialog; in the month the name needs its room.
- Pressing a day opens it, pressing a free hour starts an event there. Events and tasks are dragged to another day or
  time, with Undo.
- A day is a page of its own: its list, and what else is from that day: photos, notes begun, tasks done, what was
  finished.
- On a phone the month is a small grid with a dot for each thing (three at most) over the list of the chosen day, and
  the week is seven lists.
- Tasks are Overdue, Planned by day, Someday; done ones are one press away.

### Media

- Up next shows 6 cards, 3 on a phone, then "Show all". A card has the one thing to do next on it: Watched, Listened,
  Read, or the page you are on, which can be typed there.
- The chips are where you stand with a title, and Series. Done is by the year it was finished, each with its count.
- A title's page has the picture and your status at its side, then the next step, what it is about, its parts and what
  is linked. On a phone the next step comes right after the name.

### Articles

- An article opens in the reader, not on a page about it. The bar says how many minutes are left; the text's size and
  width are one button away and stay as they were set; the place you reached is kept and shared by every device.
- A title drops its site's name when it only repeats the site.
- Selecting words offers Highlight. All highlights are together under the third tab, by article, and one opens the
  article where it was marked.

### Music

- Every number has a name: a song list has the columns Title, Album, Plays and Length, or on a phone the length alone.
- The player is a bar in the page's own colours, under every page while something plays. It says what plays, plays,
  pauses, goes on, seeks, shuffles, repeats and shows what is next. On a phone it is a thin bar that opens to a sheet.
- "Play next" and "Add to a playlist" are in every song's menu. Songs in a playlist are dragged into order, or on a phone
  moved up and down from their menu.
- A song that can't be loaded says so and the next one plays. After three in a row the player stops.
- On Android, "Keep on this phone" is in every song's menu and on the page of an album, an artist and a playlist. A song
  that is kept has a phone beside it, and the chip "On this phone" shows only those. Without a connection the others are
  faint, and Play leaves them out.

### Files and photos

- Folders are small cells, so files are never pushed off the page. Files are a list or a grid, and the choice stays.
- On Android the field that finds words inside files is always at the top of the page, and a PDF is drawn page by page.
  From its page a file opens in another app, is shared, or is saved to the phone.
- Photos keep their shape in rows of equal height. The days of a month share rows when they are small. The years at the
  side jump, and on a phone they show while you scroll.
- The viewer goes on with a swipe or an arrow, and favourites, turns, moves and deletes without leaving.
- On Android, camera backup is one quiet line over the photos, only while it has something to say.

### Settings

- A row is a name, one line that says what it does, and its control, all in sight. A choice takes effect at once.
- Every row is in `features/settings/rows.ts` with the words people look for, which feeds the field on the page and
  Ctrl+K. On Android the rows are in `ui/SettingRows.kt`.
- Android begins with what only this phone has: camera backup, notifications and the music kept here. A setting that is
  only on the web is there too, and opens it.

## Notes that draw

A note is Markdown, and drawing never changes its text. What is under the cursor shows its signs; everything else shows
what it means.

- **Drawn in place:** headings, bold, italics, lists, tick boxes, quotes, links with the name of what they point at, code
  with its language and Copy, tables, pictures, and maths between `$` signs.
- **Tick boxes** are pressed without moving the cursor. A done line is muted and struck through.
- **Tables** are written cell by cell. Tab goes to the next cell, and the buttons above add and remove rows and columns.
- **A picture or a file** is pasted, dropped or inserted. Its place shows how far the upload is, and its text is written
  when that is done. One that fails says why and offers Try again.
- **A price isn't maths:** `$5 and $10` stays words. A formula that can't be read stays as it was typed.
- **A picture on another site** is only fetched when you press Show, because fetching it tells that site.
- Undo, copying and finding work on the Markdown, so they never depend on what is drawn.
- **On Android** a note and an article are drawn by the same code, in one page inside the app
  ([architecture.md](docs/architecture.md)). The bar above the keyboard inserts what the web's Insert row does. Selecting
  words in an article puts Highlight in the phone's own menu.
- Printing is in the light colours, whatever the theme, and draws the whole note first (`editor/print.ts`), because the
  editor draws only what is on screen.

## Dates, numbers and words

- Dates and times come from `lib/dates.ts`, and `ui/Dates.kt` on Android: the day before the month, 24 hours, the year
  only when it isn't this one. Today, Tomorrow and Yesterday are said in words. A thing's time is the clock's ("13:46",
  "Yesterday", "4 Jun 2025"), never "about 4 hours ago". How late a task is reads "Yesterday", "3 days ago", then the
  date (`daysAgo`).
- Counts come from `counted` and `plural` (`lib/utils.ts`, `ui/Dates.kt`), with separators in thousands.
- Buttons say what they do, and the message after says that it is done. A thing has one name everywhere.
- Only others are named. What you did has no name on it; what an AI did carries its name on a green mark (`ByAI`).
- "Hide from AI" is the name of a lock, because it hides nothing from you.

## Search

- Search (Ctrl+K, or the magnifier on a phone) is the one place to find or add anything. A new thing to add gets a row
  in `components/command-palette.tsx`.
- The row Enter runs is the likeliest want: the saved item with exactly that name, or a page or action, then what was
  found, then adding it. Words with a date in them offer the task first, and a link offers to save the article.
- What was found is under the page it belongs to, the best three of each and eight in all. "All 12 in Media" shows the
  rest there.
- Adding what was typed, or looking it up in a catalog, is one line of buttons at the foot, always in sight.
- Every setting is found by what it is about.
- What was added is confirmed where you are, with a way to open it. Only a new note opens, to be written in.
- On Android, the magnifier on every main screen opens it (`ui/SearchScreen.kt`), with the same rows.

## Deleting and saving

- A delete never asks first. It says what is gone, how many items were inside, and offers Undo (`useRemove`,
  `remove` on Android).
- Everything typed saves by itself. The page says Editing…, Saving…, Saved or Not saved, and says why when it matters
  (`SaveIndicator`, `SaveNotice`).
- When something outside can't be reached, say who and offer Try again. Never say that nothing was found.
- An error says what happened and what to do next. A thing that isn't there offers Recent activity, where it can be
  brought back.

## Other kinds of page

- **A panel beside a page** (the notes tree) is titled with the same `PageHeader`, so its title and rule line up with the
  page's.
- **A thing's own page** (one book, one note) has a bar with the way back and the thing's actions, then the thing. No
  page header. A folder or an album has the page header with the way to it (`Crumbs`).
- **Nothing linked yet** is one quiet "Link something" at the end, not a heading over an empty box.
- **Signing in**, joining, a new password and letting an AI app in are one narrow form (`AuthLayout`), beside the seal on
  a wide screen.
- **A dialog** has its title at the top left in the serif at 20 px, and its main button last. On a phone it comes up from
  the bottom; one with a field to type in comes down from the top, away from the keyboard.

## Keyboard

- Every page works without a mouse, and the focus is always visible. `?` lists the keys, and so does Settings.
- The first Tab offers "Skip to the page", past the list beside it. A dialog or viewer that closes gives the focus back to
  what opened it (`BackToOpener`).
- Single letters work only when nothing is being typed and no dialog is open (`lib/use-key.ts`).
- A new key goes in `components/shortcuts.tsx`.

## Type

Two faces: EB Garamond for what is said (titles, a page's sentence, your notes), and Source Sans 3 for
what is counted and pressed (rows, labels, buttons, the numbers in a table). `size-adjust` in `index.css` makes the two
sit at the same size on a line. Android has no such setting, so its sizes are the web's times 1.06 and 1.14
(`ui/Theme.kt`).

Sizes come from one scale: 10, 11, 12, 13, 14, 15 and 16 px for the sans; 17, 18, 20, 24 and 32 px for the serif. A
page's title is 32 px and its sentence 24 px. Sizes of 40 px and up are only for the one big number or date a page
opens with. A field to type in is 16 px on a phone, or iOS zooms in.

## Space and corners

A control is 32 or 36 px high with a mouse, and 44 px can be pressed on a touch screen, 48 dp on Android. Text has a
contrast of at least 4.5 to 1.

Controls and rows have corners of 6 px (`rounded-md`), cards and tiles 12 px (`rounded-xl`), sheets and dialogs 16 px
(`rounded-2xl`), pills and portraits are round, covers and small pictures 3 px, a tooltip's arrow 1 px.

## Colour

- Colours come from the tokens in `tokens.css`, never written out in a component.
- A thing wears one colour everywhere: its icon in the list, its row. Vermilion is what needs you, azurite time, ochre
  files, slate articles, indigo media, verdigris music, sap photos, tyrian notes.
- Red means it needs you, and nothing else is red.

## Pieces

| For | Use |
| --- | --- |
| A page's title, tabs and buttons | `PageHeader`, `Masthead` on Home |
| Filters and tools under it | `PageTools`, `FilterChips`, `Stepper`, `SortBy` |
| A part of a page with a title | `Section`, `SectionTitle` |
| A page or a part with nothing in it | `Teach` |
| A small switch inside a page (List and Grid) | `SegmentedControl` |
| A row that scrolls sideways | `Sideways` |
| A choice from a list | `Select`, never the browser's |
| A question | `confirm.tsx`, never the browser's |
| A word that describes a thing (a genre) | `Tag` |
| Who did it, when it wasn't you | `ByAI` |
| A title that can be changed in place | `TitleField` |
| A thing's own page with a picture at its side | `Detail` |
| A thing's menu | `HideOrDelete` at its end |
| A list or a grid that can grow long | `Rows`, `Tiles` from `components/virtual.tsx` |

## What the check holds

`pnpm check` fails when a page has its own `<h1>`, its own tab row or chips, a colour written out or taken from
Tailwind's palette, a date or a number in the browser's own words, a serif name that would be clipped, or a type size or
corner that isn't on the scale. The few files allowed to are listed in `apps/web/scripts/check-design.mjs`.
