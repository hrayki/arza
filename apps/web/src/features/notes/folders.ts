import type { FolderEntity } from "@/api/schema"

const named = ({ title }: { title: string }) => title || "Untitled"

export const byTitle = (a: { title: string }, b: { title: string }) => named(a).localeCompare(named(b), undefined, { numeric: true })

const deepest = 50

export function pathTo(folders: FolderEntity[], id: string | undefined): FolderEntity[] {
  const byId = new Map(folders.map((f) => [f.id, f]))
  const out: FolderEntity[] = []
  for (let f = id ? byId.get(id) : undefined; f && out.length < deepest; f = f.parent_id ? byId.get(f.parent_id) : undefined) out.unshift(f)
  return out
}

export const isWithin = (folders: FolderEntity[], id: string | undefined, folder: string) =>
  pathTo(folders, id).some((f) => f.id === folder)

export function folderPaths(folders: FolderEntity[]) {
  return folders
    .map((f) => ({
      id: f.id,
      path: pathTo(folders, f.id).map(named).join(" / "),
    }))
    .sort((a, b) => a.path.localeCompare(b.path, undefined, { numeric: true }))
}
