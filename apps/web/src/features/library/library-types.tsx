import { useQuery } from "@tanstack/react-query"
import { api, unwrap } from "@/api/client"
import { KINDS, MEDIA_KINDS, type MediaKind } from "./kinds"

type LibraryType = { kind: string; shown: boolean }

const typesKey = ["library", "types"] as const

export function useLibraryTypes() {
  return useQuery({
    queryKey: typesKey,
    queryFn: () =>
      Promise.all(
        MEDIA_KINDS.filter((k) => k !== "album").map(async (kind): Promise<LibraryType> => {
          const some = (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: kind, limit: 1 } } }))) ?? []
          return { kind, shown: some.length > 0 }
        }),
      ),
  })
}

export type LibraryEntry = { kind: string; label: string; path: string; icon: React.ComponentType<{ className?: string }>; media: boolean }

function libraryEntry(kind: string): LibraryEntry | undefined {
  if (kind === "album") return undefined
  if ((MEDIA_KINDS as string[]).includes(kind)) {
    const K = KINDS[kind as MediaKind]
    return { kind, label: K.plural, path: K.path, icon: K.icon, media: true }
  }
  return undefined
}

export function useShownTypes(): LibraryEntry[] {
  const { data = [] } = useLibraryTypes()
  return data.filter((t) => t.shown).flatMap((t) => libraryEntry(t.kind) ?? [])
}
