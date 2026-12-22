import type { QueryClient, QueryKey } from "@tanstack/react-query"
import type { LiveTopic } from "./schema"

export const keys = {
  me: ["me"],
  tree: ["tree"],
  notes: ["notes"],
  entities: ["entity"],
  entity: (id: string) => ["entity", id],
  links: ["entity-links"],
  search: ["search"],
  calendar: ["calendar"],
  tasks: ["tasks"],
  library: ["library"],
  series: ["series"],
  music: ["music"],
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

const titles = [keys.library, keys.series]
const files = [keys.files, keys.folders, keys.photos, keys.music]
const views = [keys.tree, keys.notes, keys.calendar, keys.tasks, ...titles, ...files]

const shownIn: Record<LiveTopic, readonly QueryKey[]> = {
  note: [keys.tree, keys.notes],
  folder: [keys.tree, keys.notes],
  event: [keys.calendar],
  task: [keys.tasks, keys.calendar],
  movie: titles,
  show: titles,
  book: titles,
  game: titles,
  podcast: titles,
  article: titles,
  series: titles,
  episode: [keys.library, keys.calendar],
  album: [keys.music],
  track: [keys.music],
  artist: [keys.music],
  playlist: [keys.music],
  music_listen: [keys.music],
  file: files,
  file_folder: files,
  import: views,
  activity: [],
  notification: [keys.notifications],
  settings: [keys.settings],
}

export function refresh(qc: QueryClient, ...topics: LiveTopic[]) {
  const stale = new Set<QueryKey>(topics.flatMap((t) => (t in shownIn ? shownIn[t] : views)))
  if (topics.some((t) => t !== "notification" && t !== "settings"))
    for (const key of [keys.links, keys.search, keys.activity]) stale.add(key)
  for (const queryKey of stale) void qc.invalidateQueries({ queryKey })
}

export function refreshEverything(qc: QueryClient) {
  refresh(qc, "import", "notification", "settings")
  void qc.invalidateQueries({ queryKey: keys.entities })
}
