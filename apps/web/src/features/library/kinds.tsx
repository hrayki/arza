import { BookOpen, Clapperboard, Disc3, Gamepad2, Mic, Newspaper, Tv, type LucideIcon } from "lucide-react"

export type MediaKind = "movie" | "show" | "book" | "game" | "album" | "podcast" | "article"

type Status = { readonly id: string; readonly label: string; readonly auto?: boolean }

export type KindInfo = {
  label: string
  plural: string
  noun: string
  path: string
  source: string
  sourceName: string
  search: string
  icon: LucideIcon
  statuses: readonly Status[]
  logLabel: string
  doneVerb: string
  shape: string
}

const watch = (done: string): Status[] => [
  { id: "want", label: "Want to watch" },
  { id: "in_progress", label: "Watching", auto: true },
  { id: "done", label: done },
  { id: "dropped", label: "Stopped" },
]

export const KINDS: Record<MediaKind, KindInfo> = {
  movie: {
    label: "Movie",
    plural: "Movies",
    noun: "movie",
    path: "/library/movies",
    source: "wikipedia",
    sourceName: "Wikipedia",
    search: "Search movies…",
    icon: Clapperboard,
    statuses: watch("Watched"),
    logLabel: "Watched",
    doneVerb: "Watched",
    shape: "aspect-[2/3]",
  },
  show: {
    label: "TV show",
    plural: "Shows",
    noun: "show",
    path: "/library/shows",
    source: "tvmaze",
    sourceName: "TVmaze",
    search: "Search TV shows…",
    icon: Tv,
    statuses: watch("Finished"),
    logLabel: "Log watch",
    doneVerb: "Watched",
    shape: "aspect-[2/3]",
  },
  book: {
    label: "Book",
    plural: "Books",
    noun: "book",
    path: "/library/books",
    source: "openlibrary",
    sourceName: "Open Library",
    search: "Search books by title or author…",
    icon: BookOpen,
    statuses: [
      { id: "want", label: "Want to read" },
      { id: "in_progress", label: "Reading", auto: true },
      { id: "done", label: "Read" },
      { id: "dropped", label: "Stopped" },
    ],
    logLabel: "Read",
    doneVerb: "Read",
    shape: "aspect-[2/3]",
  },
  game: {
    label: "Game",
    plural: "Games",
    noun: "game",
    path: "/library/games",
    source: "wikipedia",
    sourceName: "Wikipedia",
    search: "Search games…",
    icon: Gamepad2,
    statuses: [
      { id: "want", label: "Want to play" },
      { id: "in_progress", label: "Playing" },
      { id: "done", label: "Played" },
      { id: "dropped", label: "Stopped" },
    ],
    logLabel: "Played",
    doneVerb: "Played",
    shape: "aspect-[2/3]",
  },
  album: {
    label: "Album",
    plural: "Albums",
    noun: "album",
    path: "/library/music",
    source: "musicbrainz",
    sourceName: "MusicBrainz",
    search: "Search albums by title or artist…",
    icon: Disc3,
    statuses: [
      { id: "want", label: "Want to listen" },
      { id: "in_progress", label: "On rotation" },
      { id: "done", label: "Listened" },
      { id: "dropped", label: "Stopped" },
    ],
    logLabel: "Listened",
    doneVerb: "Listened",
    shape: "aspect-square",
  },
  podcast: {
    label: "Podcast",
    plural: "Podcasts",
    noun: "podcast",
    path: "/library/podcasts",
    source: "applepodcasts",
    sourceName: "Apple Podcasts",
    search: "Search podcasts…",
    icon: Mic,
    statuses: [
      { id: "want", label: "Want to listen" },
      { id: "in_progress", label: "Listening", auto: true },
      { id: "done", label: "Caught up" },
      { id: "dropped", label: "Stopped" },
    ],
    logLabel: "Listened to an episode",
    doneVerb: "Listened",
    shape: "aspect-square",
  },
  article: {
    label: "Article",
    plural: "Articles",
    noun: "article",
    path: "/library/articles",
    source: "web",
    sourceName: "the web",
    search: "Paste a link to an article…",
    icon: Newspaper,
    statuses: [
      { id: "want", label: "Read later" },
      { id: "in_progress", label: "Reading", auto: true },
      { id: "done", label: "Read" },
      { id: "dropped", label: "Archived" },
    ],
    logLabel: "Read",
    doneVerb: "Read",
    shape: "aspect-[1.91/1]",
  },
}

export const kindInfo = (k: string): KindInfo => KINDS[k as MediaKind] ?? KINDS.movie

export const MEDIA_KINDS = Object.keys(KINDS) as MediaKind[]
