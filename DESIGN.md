# Design

How Arza's web app is laid out so every page feels like the same tool. The visual tokens (paper and ink, the two
typefaces, the fresco colours) live in `apps/web/src/index.css`.

## The frame

- On a wide screen, a sidebar sits beside the page: **Recent activity** at the top, followed by **Workshop** (Schedule,
  Notes, Files and photos), **Library** (Books, Movies and shows, Games, Podcasts, Articles, Music), and **Ledgers**
  (Money, Food, Training and body — any ledger view can be hidden in Settings). **Connect your AI** and **Settings** sit
  at the bottom. Each row has an icon in its thing's colour and a name. The sidebar folds to icons, and stays folded
  below 1024 px and beside Settings.
- Things browsed with the same question share one page with tabs rather than extra sidebar rows (for example, Movies
  with Shows, or a folder's Files with its Photos gallery).
- On a phone, the bottom bar holds **Activity**, **Schedule**, **Library**, **Ledgers** and **More**. The top bar
  names the page, and tapping it opens a sheet of every visible page.
- Every page is registered once in `components/places.tsx`, which feeds the sidebar, the phone sheet and quick search.

## A page

Every page starts with `PageHeader` from `components/page.tsx`:

- its title, in the serif, in the same place on every page;
- its views as tabs beside the title (Overview, Transactions);
- page actions on the right, the main button last (`PageActions`);
- a rule beneath.

Then, when needed, one `PageTools` row: filters or a date `Stepper` on the left, sort and layout controls on the right.
On a phone the top bar already names the page, so the header doesn't repeat the title.

## What a page says

- **Recent activity** is the landing page: what changed lately (by you or your AI), with one-click undo.
- **Ledgers** open with their one answer in the large size (what's left to spend this month, what's left to eat today,
  how training is trending), followed by what's current. Charts and long histories live on their own tab.
- **Days** use the week strip (`components/week-strip.tsx`); months use a `Stepper`.
- **Notes** open on the last note with the cursor at the end, and support KaTeX math.
- **Files** show the file itself (preview, photo gallery, audio player, download) and any linked items — never a dump of
  extracted text. Locked files carry a single locked state that also hides them from AI.
- Items without artwork get a generated cover from their title and colour, folders in their kind's colour, and files
  with their extension.

## Other kinds of page

- **A side panel** (the notes tree, the calendar's task list, Settings sections) uses `PageHeader` so its title and rule
  line up with the main page.
- **An item's own page** (one book, one game, one note, one file) has a top bar with the way back and its actions, then
  the content. No page header.

## Type

Two faces: **EB Garamond** for titles, notes and reading, and **Source Sans 3** for rows, labels, buttons and numbers.

Sizes come from one scale: `10, 11, 12, 13, 14, 15, 16 px` for sans; `17, 18, 20, 24, 32 px` for serif. A page title is
`32 px`. Sizes of `40 px` and up are reserved for the single big number a ledger page opens with.

## Corners

Controls and rows `6 px` (`rounded-md`), cards and tiles `12 px` (`rounded-xl`), sheets and dialogs `16 px`
(`rounded-2xl`), pills and avatars round, covers and thumbnails `3 px`, chart marks `1 px`.

## Colour

- Colours come from the tokens in `index.css`, never hardcoded in components.
- Each area wears one colour everywhere (sidebar icon, charts, badges): azurite for schedule, ochre for food, green
  earth for money, madder for body and training, vermilion for what needs attention.
- Red means something needs you, and nothing else is red.

## Pieces

| For | Use |
| --- | --- |
| A page's title, tabs and buttons | `PageHeader`, `PageActions` |
| Filters and tools under it | `PageTools`, `FilterChips`, `Stepper` |
| A small inline switch | `SegmentedControl` |
| A titled section | `Card`, `Section` |
| A choice from a list | `Select`, never the browser's |
| A confirmation | `confirm.tsx`, never the browser's |

## What the check holds

`pnpm check` fails if a page defines its own `<h1>`, its own tab row or filter chips, a hardcoded colour, or a type size
or radius off the scale. Exceptions live in `apps/web/scripts/check-design.mjs`.
