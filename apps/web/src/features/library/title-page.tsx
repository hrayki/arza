import { Navigate, useNavigate, useParams } from "@tanstack/react-router"
import { BookCopy, Layers, MoreHorizontal, RefreshCw, Trash2 } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { ApiError } from "@/api/client"
import { useEntity } from "@/api/hooks"
import { isOneOf } from "@/api/items"
import type { BookChange, TitleEntity } from "@/api/schema"
import { Clamp, Detail, Fact, Facts } from "@/components/detail"
import { EntityLinks } from "@/components/entity-links"
import { BackLink, BarButton, barButton, Page, Tag, TopBar } from "@/components/page"
import { mediaDoors, useBelongsTo } from "@/components/places"
import { Missing } from "@/components/route-error"
import { TitleField } from "@/components/saving"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { useDocumentTitle } from "@/lib/document-title"
import { save, useEdits } from "@/lib/editing"
import { useRemove } from "@/lib/remove"
import { cn, plural } from "@/lib/utils"
import { coverOf, statusesFor, useRefreshMedia } from "./api"
import { Attribution, Poster, StatusPicker } from "./bits"
import { Editions } from "./editions"
import { kindInfo, MEDIA_KINDS } from "./kinds"
import { Episodes } from "./title-episodes"
import { NextEpisode, NextForBook, NextSteps } from "./title-next"
import { ExternalLinks, factsOf, plainText } from "./title-parts"
import { AddToSeries, InSeries } from "./title-series"

type MediaTitle = Exclude<TitleEntity, { type: "article" }>

export function TitlePage() {
  const { id } = useParams({ from: "/app/library/$id" })
  const { data: entity, error } = useEntity(id)
  useDocumentTitle(entity?.title)
  const bar = <TopBar back={<BackLink to="/library" label="Media" />} />
  const missing = (
    <Page bar={bar}>
      <Missing what="title" to="/library" place="Media" />
    </Page>
  )
  if (error instanceof ApiError && error.status === 404) return missing
  if (!entity) return <Page bar={bar}>{null}</Page>
  if (entity.type === "episode" && entity.parent_id) return <Navigate to="/library/$id" params={{ id: entity.parent_id }} replace />
  if (entity.type === "album") return <Navigate to="/music/$id" params={{ id: entity.id }} replace />
  if (entity.type === "article") return <Navigate to="/library/$id/read" params={{ id: entity.id }} replace />
  return isOneOf(entity, MEDIA_KINDS) ? <Title key={entity.id} entity={entity} /> : missing
}

const mostGenres = 4

function Title({ entity: kept }: { entity: MediaTitle }) {
  const edits = useEdits(kept)
  const entity = edits.over(kept)
  const info = kindInfo(entity.type)
  const [picking, setPicking] = useState<"edition" | "series">()
  useBelongsTo(info.path)

  const set = (properties: BookChange) => save(edits, { properties })
  const { status, finished_on: day } = entity.properties
  const done = status === "done"
  const facts = factsOf(entity)
  const { genres = [], overview } = entity.metadata
  const about = overview ? plainText(overview) : ""
  const page = entity.type === "book" ? (entity.properties.current_page ?? 0) : 0
  const reading = entity.type === "book" && !done && (status === "in_progress" || page > 0)
  const episodic = entity.type === "show" || entity.type === "podcast"

  return (
    <Page bar={<Bar kept={kept} onPick={setPicking} />}>
      <Detail
        picture={
          <Poster
            src={coverOf(entity, "l")}
            title={entity.title}
            kind={entity.type}
            className="w-full shadow-md @max-3xl:mx-auto @max-3xl:w-36"
          />
        }
        title={
          <div className="@max-3xl:text-center">
            <TitleField
              item={kept}
              required
              className="font-serif text-[32px] leading-[1.25] font-medium tracking-tight text-balance italic max-md:text-[24px] @max-3xl:text-center"
            />
            {facts.length > 0 && <div className="mt-1 text-[15px] text-muted-foreground">{facts.join(" · ")}</div>}
            {genres.length > 0 && (
              <div className="mt-3 flex flex-wrap gap-1 @max-3xl:justify-center">
                {genres.slice(0, mostGenres).map((g) => (
                  <Tag key={g}>{g}</Tag>
                ))}
              </div>
            )}
          </div>
        }
        next={
          episodic ? (
            <NextEpisode of={entity.id} podcast={entity.type === "podcast"} />
          ) : reading && entity.type === "book" ? (
            <NextForBook book={entity} onChange={(current_page) => set({ current_page })} onDone={() => set({ status: "done" })} />
          ) : done ? undefined : (
            <NextSteps entity={entity} onStart={() => set({ status: "in_progress" })} onDone={() => set({ status: "done" })} />
          )
        }
        rail={
          <>
            <StatusPicker
              className="min-w-40 flex-1 @3xl:w-full"
              value={status}
              options={statusesFor(entity.type)}
              onChange={(to) => set({ status: to })}
            />
            {done && (
              <label className="flex items-center gap-2 text-[13px] text-muted-foreground">
                <span className="shrink-0">On</span>
                <Input
                  type="date"
                  aria-label={`Day you finished it`}
                  value={day ?? ""}
                  onChange={(e) => set({ finished_on: e.target.value || null })}
                />
              </label>
            )}
            <ExternalLinks entity={entity} />
          </>
        }
      >
        {about && <Clamp text={about} />}
        {(entity.type === "show" || entity.type === "podcast") && <Episodes of={entity} />}
        {entity.type === "game" && (
          <Facts className="mt-6">
            {entity.metadata.publishers && <Fact label="Publisher">{entity.metadata.publishers.join(", ")}</Fact>}
            {entity.metadata.platforms && <Fact label="Platforms">{entity.metadata.platforms.join(", ")}</Fact>}
          </Facts>
        )}
        <InSeries entity={entity} />
        <EntityLinks entityId={entity.id} className="mt-8" />
        {entity.metadata_source && <Attribution className="mt-8" source={entity.metadata_source} kind={entity.type} />}
      </Detail>
      {picking === "edition" && entity.type === "book" && (
        <Editions bookId={entity.id} current={entity.properties.edition_id} onClose={() => setPicking(undefined)} />
      )}
      {picking === "series" && <AddToSeries entity={entity} onClose={() => setPicking(undefined)} />}
    </Page>
  )
}

function Bar({ kept, onPick }: { kept: MediaTitle; onPick: (what: "edition" | "series") => void }) {
  const info = kindInfo(kept.type)
  const remove = useRemove()
  const navigate = useNavigate()
  const refresh = useRefreshMedia()
  const section = mediaDoors.find((d) => d.to === info.path)?.label ?? info.plural
  return (
    <TopBar back={<BackLink to={info.path} label={section} />}>
      {(kept.type === "show" || kept.type === "podcast") && (
        <BarButton
          icon={<RefreshCw className={cn(refresh.isPending && "animate-spin")} />}
          label="Look for new episodes"
          disabled={refresh.isPending}
          onClick={() =>
            refresh.mutate(kept.id, {
              onSuccess: (r) => void toast.success(r.added > 0 ? `${plural(r.added, "new episode")}` : "No new episodes"),
            })
          }
        />
      )}
      {kept.type === "book" && kept.metadata.provider_id && (
        <BarButton icon={<BookCopy />} label="Edition" onClick={() => onPick("edition")} />
      )}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button className={barButton} title="More" aria-label="More">
            <MoreHorizontal />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={() => onPick("series")}>
            <Layers />
            Add to a series
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem variant="destructive" onSelect={() => void remove(kept, () => void navigate({ to: info.path }))}>
            <Trash2 />
            Delete
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </TopBar>
  )
}
