import { Check, Play } from "lucide-react"
import type { ReactNode } from "react"
import type { BookEntity, TitleEntity } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { fullDay } from "@/lib/dates"
import { useMarkEpisodes, useShowEpisodes, type EpisodeItem } from "./api"
import { Progress } from "./bits"
import { kindInfo } from "./kinds"
import { nextOf, seenOf, soonest } from "./title-episodes"
import { PageProgress } from "./title-parts"

const Panel = ({ children }: { children: ReactNode }) => <div className="rounded-xl border bg-card p-5 max-md:p-4">{children}</div>

const Name = ({ children }: { children: ReactNode }) => <p className="font-serif text-[20px] leading-7 font-medium">{children}</p>

const About = ({ children }: { children: ReactNode }) => <p className="mt-0.5 text-[13px] text-muted-foreground">{children}</p>

const code = (e: EpisodeItem) => `S${e.season}E${e.number}`

export function NextEpisode({ of, podcast }: { of: string; podcast: boolean }) {
  const { data: episodes = [] } = useShowEpisodes(of)
  const mark = useMarkEpisodes()
  const next = nextOf(episodes, podcast)
  const coming = soonest(episodes)
  const { done, total } = seenOf(episodes, podcast)
  const verb = podcast ? "listened" : "watched"
  if (episodes.length === 0) return null
  if (!next)
    return (
      <Panel>
        <Name>{total > 0 ? `You’ve ${podcast ? "heard" : "seen"} every episode that’s out` : "No episode is out yet"}</Name>
        {coming && (
          <About>
            {podcast ? coming.title : `${code(coming)}, ${coming.title},`} comes out on {fullDay(coming.metadata.aired ?? "")}.
          </About>
        )}
      </Panel>
    )
  const { aired, runtime } = next.metadata
  return (
    <Panel>
      <div className="flex items-center gap-4 max-sm:flex-col max-sm:items-stretch">
        <div className="min-w-0 flex-1">
          <Name>
            {!podcast && <span className="mr-2 text-muted-foreground lining-nums">{code(next)}</span>}
            {next.title}
          </Name>
          <About>{[aired && fullDay(aired), runtime && `${runtime} min`].filter(Boolean).join(" · ")}</About>
        </div>
        <Button disabled={mark.isPending} onClick={() => mark.mutate({ ids: [next.id], done: true })}>
          <Check className="size-4" /> Mark {verb}
        </Button>
      </div>
      {!podcast && total > 0 && <Progress done={done} total={total} className="mt-4 h-1.5" />}
    </Panel>
  )
}

export function NextForBook({ book, onChange, onDone }: { book: BookEntity; onChange: (page: number) => void; onDone: () => void }) {
  return (
    <Panel>
      <PageProgress page={book.properties.current_page ?? 0} pages={book.metadata.pages} onChange={onChange}>
        <Button variant="outline" onClick={onDone}>
          <Check className="size-4" /> Mark read
        </Button>
      </PageProgress>
    </Panel>
  )
}

const starts: Partial<Record<TitleEntity["type"], string>> = { book: "Start reading", game: "Start playing" }

export function NextSteps({ entity, onStart, onDone }: { entity: TitleEntity; onStart: () => void; onDone: () => void }) {
  const { status } = entity.properties
  const start = status !== "in_progress" && starts[entity.type]
  return (
    <div className="flex flex-wrap gap-2">
      {start && (
        <Button onClick={onStart}>
          <Play className="size-4" /> {start}
        </Button>
      )}
      <Button variant={start ? "outline" : "default"} onClick={onDone}>
        <Check className="size-4" /> Mark {kindInfo(entity.type).doneVerb.toLowerCase()}
      </Button>
    </div>
  )
}
