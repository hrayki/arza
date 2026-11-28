import { useQuery } from "@tanstack/react-query"
import { Disc3, Music, Pause, Play } from "lucide-react"
import { useState } from "react"
import { api, unwrapList, type EntitySummary } from "@/api/client"
import { Card, EmptyState, Page, PageHeader } from "@/components/page"
import { fmtDuration } from "@/lib/format"

export function MusicPage() {
  const [tab, setTab] = useState<"tracks" | "albums" | "artists">("tracks")
  const [playing, setPlaying] = useState<EntitySummary | null>(null)

  const { data: tracks = [] } = useQuery({
    queryKey: ["entities", "track"],
    queryFn: () => unwrapList(api.GET("/api/v1/entities", { params: { query: { type: "track", limit: 500 } } })),
  })

  const { data: albums = [] } = useQuery({
    queryKey: ["entities", "album"],
    queryFn: () => unwrapList(api.GET("/api/v1/entities", { params: { query: { type: "album", limit: 500 } } })),
  })

  const { data: artists = [] } = useQuery({
    queryKey: ["entities", "artist"],
    queryFn: () => unwrapList(api.GET("/api/v1/entities", { params: { query: { type: "artist", limit: 500 } } })),
  })

  const artistName = new Map(artists.map((a) => [a.id, a.title]))
  const albumName = new Map(albums.map((a) => [a.id, a.title]))
  const playingFileId = playing?.properties?.file as string | undefined

  return (
    <Page>
      <PageHeader
        title="Music"
        count={tracks.length}
        description="Upload audio into your Music folder in Files. Stream here or sync offline on Android."
        tabs={{
          value: tab,
          options: [
            ["tracks", "Tracks"],
            ["albums", "Albums"],
            ["artists", "Artists"],
          ],
          onChange: setTab,
        }}
      />

      {playing && playingFileId && (
        <Card className="mb-5 flex flex-wrap items-center justify-between gap-4 py-3">
          <div className="flex items-center gap-3">
            <Disc3 className="size-5 text-madder" />
            <div>
              <p className="text-sm font-medium">{playing.title}</p>
              <p className="text-xs text-muted-foreground">
                {artistName.get(String(playing.properties?.artist ?? "")) ?? "Unknown artist"}
              </p>
            </div>
          </div>
          <audio controls autoPlay src={`/api/v1/files/${playingFileId}/content`} className="h-9 max-w-md flex-1" />
        </Card>
      )}

      {tab === "tracks" &&
        (tracks.length === 0 ? (
          <EmptyState title="No music yet" body="Upload audio files into the built-in Music folder under Files." />
        ) : (
          <Card className="divide-y p-0">
            {tracks.map((t) => {
              const isCurrent = playing?.id === t.id
              return (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => setPlaying(isCurrent ? null : t)}
                  className="flex w-full items-center justify-between gap-3 px-4 py-2.5 text-left hover:bg-accent/50"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    {isCurrent ? <Pause className="size-4 text-madder" /> : <Play className="size-4 text-muted-foreground" />}
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium">{t.title}</p>
                      <p className="truncate text-xs text-muted-foreground">
                        {artistName.get(String(t.properties?.artist ?? "")) ?? "Unknown artist"}
                        {albumName.get(String(t.properties?.album ?? "")) ? ` · ${albumName.get(String(t.properties?.album ?? ""))}` : ""}
                      </p>
                    </div>
                  </div>
                  <span className="text-xs text-muted-foreground tabular-nums">{fmtDuration(Number(t.properties?.duration ?? 0))}</span>
                </button>
              )
            })}
          </Card>
        ))}

      {tab === "albums" && (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
          {albums.map((a) => (
            <Card key={a.id} className="p-4">
              <Music className="mb-2 size-5 text-madder" />
              <p className="truncate text-sm font-medium">{a.title}</p>
              <p className="truncate text-xs text-muted-foreground">{artistName.get(String(a.properties?.artist ?? "")) ?? ""}</p>
            </Card>
          ))}
        </div>
      )}

      {tab === "artists" && (
        <Card className="divide-y p-0">
          {artists.map((a) => (
            <div key={a.id} className="px-4 py-3 text-sm font-medium">
              {a.title}
            </div>
          ))}
        </Card>
      )}
    </Page>
  )
}
