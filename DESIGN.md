# Design

How Arza's web app is laid out, so every page is built the same way. The look itself (paper and ink, the two
typefaces, the fresco's colours) is in `apps/web/src/index.css`. The Android app has its own screens, but search,
deleting and saving work the same there and use the same words.

## The frame

- On a wide screen, a list sits beside the page: Calendar, Notes, Articles, Media, Music, Files and Photos, with
  Settings and Recent activity at its foot. Every page is in it, one click from anywhere. Each row is an icon in its
  thing's colour and a name. The list folds to icons, and stays folded below 1024 px and beside Settings.
- Things browsed with the same question share one page with tabs: movies, shows, books, games and podcasts are the
  tabs of Media, and its title shows them all together.
- On a phone, the bar at the bottom holds Calendar, Notes, Media and Files. The top bar names the page, and tapping
  the name opens a sheet of every page. A sideways swipe moves between a page's tabs.
- A new page goes in `components/places.tsx`. That one list feeds the list beside the page, the phone's sheet and
  search.

## A page

Every page starts with `PageHeader` from `components/page.tsx`:

- its title, in the serif, in the same place on every page;
- its views as tabs beside the title (Movies, Shows, Books);
- what can be done, on the right, the main button last;
- a rule beneath.

Then, if the page needs it, one `PageTools` row: what shapes the list on the left (`FilterChips`, or a `Stepper` for a
month or a week), and how it's sorted and laid out on the right.

On a phone the top bar already names the page, so the header doesn't repeat the title.

## What a page says

- It opens with its one answer: what's up next on Media, how many plays in Music's stats. A number goes in the big size.
- Then the detail behind it: the shelf, the top songs and artists.
- Months, weeks and days are stepped through with a `Stepper`.
- Something with no picture gets one made: a cover from its title, in the colour its name picks; a folder in its
  kind's colour; a file with its extension.

## Search

- Search (Ctrl+K, or the magnifier on a phone) is the one place to find or add anything. A new thing to add gets a row
  in `components/command-palette.tsx`.
- The row Enter runs is the likeliest want: the saved item with exactly that name, or a page or action, then what was
  found, then adding it. Words with a date in them offer the task first, and a link offers to save the article.
- What was added is confirmed where you are, with a way to open it. Only a new note opens, to be written in.
- On Android, the + and the magnifier on every main screen open it (`ui/SearchScreen.kt`), with the same rows in the same
  order.

## Deleting and saving

- A delete never asks first. It says what is gone, how many items were inside, and offers Undo (`useRemove`,
  `remove` on Android).
- Everything typed saves by itself. The page says Editing…, Saving…, Saved or Not saved, and says why when it matters
  (`SaveIndicator`, `SaveNotice`).
- When something outside can't be reached, say who and offer Try again. Never say that nothing was found.
- "Hide from AI" is the name of a lock, because it hides nothing from you.

## Other kinds of page

- **A panel beside a page** (the notes tree, the calendar's tasks, Settings' sections) is titled with the same
  `PageHeader`, so its title and rule line up with the page's.
- **A thing's own page** (one book, one note) has a bar with the way back and the thing's actions, then the thing. No
  page header.

## Type

Two faces: EB Garamond for what is said (titles, a page's sentence, your notes), and Source Sans 3 for
what is counted and pressed (rows, labels, buttons, the numbers in a table). `size-adjust` in `index.css` makes the two
sit at the same size on a line. Labels set in the serif use small capitals (`small-caps`).

Sizes come from one scale: 10, 11, 12, 13, 14, 15 and 16 px for the sans; 17, 18, 20, 24 and 32 px for the serif. A
page's title is 32 px and its sentence 24 px. Sizes of 40 px and up are only for the one big number or date a page
opens with.

## Corners

Controls and rows 6 px (`rounded-md`), cards and tiles 12 px (`rounded-xl`), sheets and dialogs 16 px
(`rounded-2xl`), pills and portraits round, covers and small pictures 3 px, a tooltip's arrow 1 px.

## Colour

- Colours come from the tokens in `index.css`, never written out in a component.
- A thing wears one colour everywhere: its icon in the list, its row. Vermilion is what needs you, azurite time, ochre
  files, slate articles, indigo media, verdigris music, sap photos, tyrian notes.
- Red means it needs you, and nothing else is red.

## Pieces

| For | Use |
| --- | --- |
| A page's title, tabs and buttons | `PageHeader` |
| Filters and tools under it | `PageTools`, `FilterChips`, `Stepper` |
| A small switch inside a page (Read and change, Read only) | `SegmentedControl` |
| A part of a page with a title | `Card`, `Section` |
| A choice from a list | `Select`, never the browser's |
| A question | `confirm.tsx`, never the browser's |
| A word that describes a thing (a genre) | `Tag` |
| A title that can be changed in place | `TitleField` |
| A list or a grid that can grow long | `Rows`, `Tiles` from `components/virtual.tsx` |

## What the check holds

`pnpm check` fails when a page has its own `<h1>`, its own tab row or chips, a colour written out or taken from
Tailwind's palette, or a type size or corner that isn't on the scale. The few files allowed to are listed in
`apps/web/scripts/check-design.mjs`.
