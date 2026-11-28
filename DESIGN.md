# Design

How Arza's web app is laid out, so every page is built the same way. The look itself (paper and ink, the two
typefaces, the fresco's colours) is in `apps/web/src/index.css`.

## The frame

- On a wide screen, a list sits beside the page: Chat and Workshop, then the headings Today, Library and Ledgers with
  their pages beneath. Every page is in it, one click from anywhere. Each row is an icon in its thing's colour and a
  name. The list folds to icons, and stays folded below 1024 px and beside Settings.
- Things browsed with the same question share one page with tabs rather than two rows in the list: movies with shows,
  organisations with people.
- On a phone, the bar at the bottom holds Today, Library, the seal for the chat, Ledgers and Workshop. The top bar
  names the page, and tapping the name opens a sheet of every page.
- A new page goes in `components/places.tsx`. That one list feeds the list beside the page, the phone's sheet and
  search.

## A page

Every page starts with `PageHeader` from `components/page.tsx`:

- its title, in the serif, in the same place on every page;
- its views as tabs beside the title (Overview, Transactions);
- what can be done, on the right, the main button last. A part of the page that owns a button puts it there with
  `PageActions`;
- a rule beneath.

Then, if the page needs it, one `PageTools` row: what shapes the list on the left (`FilterChips`, or a `Stepper` for a
month or a week), and how it's sorted and laid out on the right.

On a phone the top bar already names the page, so the header doesn't repeat the title.

## What a page says

- It opens with its one answer, in the big size: what's left to spend this month, what's left to eat today, how the
  body is doing.
- Then what's for now (bills coming, today's meals, the latest), each linking to all of it. Year charts, daily
  breakdowns and long histories go on a tab of their own (Reports, Trends, History).
- Days are stepped through with the week strip (`components/week-strip.tsx`: seven days, each with a ring for how it
  went), months with a `Stepper`.
- Something with no picture gets one made: a cover from its title, in the colour its name picks; a folder in its
  kind's colour; a file with its extension.

## Other kinds of page

- **A panel beside a page** (the notes tree, the calendar's tasks, Settings' sections) is titled with the same
  `PageHeader`, so its title and rule line up with the page's.
- **A thing's own page** (one book, one person, one note) has a bar with the way back and the thing's actions, then
  the thing. No page header.
- **The two letters,** Today and The week, are written like letters: a date for a masthead, a sentence, then the day.
  They keep their own top on purpose.

## Type

Two faces: EB Garamond for what is said (titles, the day's brief, Arza's answers, your notes), and Source Sans 3 for
what is counted and pressed (rows, labels, buttons, the numbers in a table).

Sizes come from one scale: 10, 11, 12, 13, 14, 15 and 16 px for the sans; 17, 18, 20, 24 and 32 px for the serif. A
page's title is 32 px and its sentence 24 px. Sizes of 40 px and up are only for the one big number or date a page
opens with.

## Corners

Controls and rows 6 px (`rounded-md`), cards and tiles 12 px (`rounded-xl`), sheets and dialogs 16 px
(`rounded-2xl`), pills and portraits round, covers and small pictures 3 px, the marks in a chart 1 px.

## Colour

- Colours come from the tokens in `index.css`, never written out in a component.
- A thing wears one colour everywhere: its icon in the list, its chart, its row. Vermilion is today and what needs
  you, azurite is time, ochre food, green earth money, madder the body, tyrian and gold Arza's own hand.
- Red means it needs you, and nothing else is red.

## Pieces

| For | Use |
| --- | --- |
| A page's title, tabs and buttons | `PageHeader`, `PageActions` |
| Filters and tools under it | `PageTools`, `FilterChips`, `Stepper` |
| A small switch inside a page (Mine, Household) | `SegmentedControl` |
| A part of a page with a title | `Card`, `Section` |
| A choice from a list | `Select`, never the browser's |
| A question | `confirm.tsx`, never the browser's |

## What the check holds

`pnpm check` fails when a page has its own `<h1>`, its own tab row or filter chips, a colour written out, or a type
size or corner that isn't on the scale. The few files allowed to are listed in `apps/web/scripts/check-design.mjs`.
