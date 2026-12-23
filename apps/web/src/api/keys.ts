import type { QueryClient, QueryKey } from "@tanstack/react-query"
import type { Entity, LiveEvent, LiveTopic, Subject, TitleKind } from "./schema"

const library = ["library"] as const
const music = ["music"] as const
const notes = ["notes"] as const
const tree = ["tree"] as const

export const keys = {
  me: ["me"],
  home: ["home"],
  tree,
  treeFolders: [...tree, "folders"],
  notesIn: (folder: string | undefined) => [...tree, "in", folder ?? "top"],
  notes,
  noteCards: (folder: string | undefined) => [...notes, "cards", folder ?? "all"],
  entities: ["entity"],
  entity: (id: string) => ["entity", id],
  links: ["entity-links"],
  search: ["search"],
  lately: ["lately"],
  calendar: ["calendar"],
  days: ["days"],
  tasks: ["tasks"],
  library,
  titles: (kind: TitleKind) => [...library, "list", kind],
  episodes: [...library, "episodes"],
  highlights: [...library, "highlights"],
  upNext: [...library, "up-next"],
  series: ["series"],
  music,
  musicLibrary: [...music, "library"],
  songs: [...music, "songs"],
  listens: [...music, "stats"],
  photos: ["photos"],
  files: ["files"],
  folders: ["file-folders"],
  activity: ["activity"],
  notifications: ["notifications"],
  settings: ["settings"],
  update: ["system-update"],
  tokens: ["tokens"],
  grants: ["oauth-grants"],
  sessions: ["account", "sessions"],
} as const

const title = (kind: TitleKind): readonly QueryKey[] => [keys.titles(kind), keys.upNext, keys.series, keys.home, keys.days]
const files = [keys.files, keys.folders, keys.photos, keys.days, keys.music]
const views = [keys.home, keys.tree, keys.notes, keys.calendar, keys.tasks, keys.library, keys.series, ...files]
const anywhere = [keys.links, keys.search, keys.lately, keys.activity]

const shownIn: Record<LiveTopic, readonly QueryKey[]> = {
  note: [keys.home, keys.days, keys.tree, keys.notes, ...anywhere],
  folder: [keys.home, keys.tree, keys.notes, keys.entities, ...anywhere],
  event: [keys.home, keys.days, keys.calendar, ...anywhere],
  task: [keys.home, keys.days, keys.tasks, keys.calendar, ...anywhere],
  movie: [...title("movie"), ...anywhere],
  show: [...title("show"), keys.episodes, ...anywhere],
  book: [...title("book"), ...anywhere],
  game: [...title("game"), ...anywhere],
  podcast: [...title("podcast"), keys.episodes, ...anywhere],
  article: [keys.home, keys.days, keys.titles("article"), keys.highlights, ...anywhere],
  series: [keys.home, keys.series, keys.upNext, ...anywhere],
  episode: [keys.home, keys.titles("show"), keys.titles("podcast"), keys.upNext, keys.episodes, keys.series, keys.activity],
  album: [keys.music, ...anywhere],
  track: [keys.music, ...anywhere],
  artist: [keys.music, ...anywhere],
  playlist: [keys.musicLibrary, keys.songs, ...anywhere],
  music_listen: [keys.listens, keys.songs],
  file: [keys.home, ...files, ...anywhere],
  file_folder: [keys.home, ...files, keys.entities, ...anywhere],
  import: [...views, ...anywhere],
  activity: [keys.activity],
  notification: [keys.notifications],
  settings: [keys.home, keys.days, keys.calendar, keys.photos, keys.library, keys.settings, keys.activity],
}

const textShownIn: Partial<Record<Topic, readonly QueryKey[]>> = {
  note: [keys.home, keys.notes],
  article: [keys.highlights],
}

type Topic = LiveTopic | Subject
type Parts = LiveEvent["fields"]

const known = (topic: Topic): topic is LiveTopic => topic in shownIn

const shows = (topic: Topic, parts: Parts): readonly QueryKey[] => {
  if (!known(topic)) return [...views, ...anywhere]
  if (parts?.length === 1 && parts[0] === "body") return [...(textShownIn[topic] ?? []), keys.links, keys.search, keys.activity]
  return shownIn[topic]
}

function stale(qc: QueryClient, shown: Iterable<QueryKey>) {
  for (const queryKey of new Set(shown)) void qc.invalidateQueries({ queryKey })
}

export function refresh(qc: QueryClient, ...topics: (Topic | undefined)[]) {
  stale(
    qc,
    topics.flatMap((t) => shows(t ?? "import", undefined)),
  )
}

const changedHere = new Set<string>()
const remembered = 200

export function keepItem(qc: QueryClient, item: Entity, parts?: Parts) {
  changedHere.add(`${item.id} ${item.version}`)
  if (changedHere.size > remembered) changedHere.delete([...changedHere][0])
  qc.setQueryData<Entity>(keys.entity(item.id), (kept) => (kept && kept.version > item.version ? kept : item))
  if (parts) stale(qc, shows(item.type, parts))
}

export function refreshChanged(qc: QueryClient, events: LiveEvent[]) {
  const others = events.filter((e) => !changedHere.has(`${e.id} ${e.version}`))
  const ids = new Set(others.flatMap((e) => [e.id, e.parent_id]))
  stale(qc, [...others.flatMap((e) => shows(e.type, e.fields)), ...[...ids].flatMap((id) => (id ? [keys.entity(id)] : []))])
}

export function refreshEverything(qc: QueryClient) {
  refresh(qc, "import", "notification", "settings")
  void qc.invalidateQueries({ queryKey: keys.entities })
}
