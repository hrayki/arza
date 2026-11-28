import { useQueryClient } from "@tanstack/react-query"
import { Link, Navigate, useNavigate, useParams } from "@tanstack/react-router"
import { BookOpen, MoreHorizontal, Plus, Trash2 } from "lucide-react"
import { useEffect, useState } from "react"
import { toast } from "sonner"
import { api, ApiError, unwrap, type Entity } from "@/api/client"
import { useBacklinks, useEntity, useUpdateEntity } from "@/api/hooks"
import { Clamp, Detail, Facts, History, type HistoryRow } from "@/components/detail"
import { BackLink, barButton, Page, Section, TopBar } from "@/components/page"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { EntityNotes } from "@/features/editor/entity-notes"
import { backlinkRows } from "@/features/people/item-page"
import { HistoryButton, EntityMargin } from "@/features/history/history-button"
import { TagEditor } from "@/features/notes/note-page"
import { useOpenEntity } from "@/lib/open-entity"
import { cn } from "@/lib/utils"
import { libraryKeys, mediaMeta, statusesFor } from "./api"
import { Attribution, Poster, StatusPicker } from "./bits"
import { kindInfo } from "./kinds"
import { WorkLinks } from "./works"
import { LogViewingButton } from "./title-viewings"
import { Episodes } from "./title-episodes"
import { ExternalLinks, kindFacts, PageCell, PageProgress, plainText, Tracklist } from "./title-parts"

const md = mediaMeta

export function TitlePage() {
  const { id } = useParams({ from: "/app/library/$id" })
  const { data: entity, error } = useEntity(id)
  if (error instanceof ApiError && error.status === 404) {
    return <div className="p-10 text-sm text-muted-foreground">This title doesn’t exist (or was deleted).</div>
  }
  if (!entity) return null
  if (entity.type === "episode" && entity.parent_id) {
    return <Redirect to={entity.parent_id} />
  }
  if (entity.type === "album") return <Navigate to="/music/$id" params={{ id: entity.id }} replace />
  return <Title key={entity.id} entity={entity} />
}

function Redirect({ to }: { to: string }) {
  const navigate = useNavigate()
  useEffect(() => {
    navigate({ to: "/library/$id", params: { id: to }, replace: true })
  }, [navigate, to])
  return null
}

function Title({ entity }: { entity: Entity }) {
  const update = useUpdateEntity()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const { data: backlinks = [] } = useBacklinks(entity.id)
  const openEntity = useOpenEntity()
  const isShow = entity.type === "show"
  const isBook = entity.type === "book"
  const info = kindInfo(entity.type)
  const back = [info.path, info.plural] as const
  const props = entity.properties as Record<string, unknown>
  const [title, setTitle] = useState(entity.title)

  const setProp = (patch: Record<string, unknown>) =>
    update.mutate(
      { id: entity.id, properties: patch },
      {
        onSuccess: () => qc.invalidateQueries({ queryKey: libraryKeys.all }),
      },
    )

  const remove = async () => {
    await unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id: entity.id } } }))
    qc.invalidateQueries({ queryKey: libraryKeys.all })
    navigate({ to: back[0] })
    toast(`Moved “${entity.title}” to the trash`, {
      action: {
        label: "Undo",
        onClick: async () => {
          const [last] = (await unwrap(api.GET("/api/v1/activity", { params: { query: { entity_id: entity.id, limit: 1 } } }))) ?? []
          if (last?.action === "deleted") await unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id: last.id } } }))
          qc.invalidateQueries({ queryKey: libraryKeys.all })
        },
      },
    })
  }

  const facts = [
    isBook || entity.type === "album" || entity.type === "podcast" || entity.type === "article"
      ? ((md(entity, "authors") as string[] | undefined) ?? []).join(", ")
      : null,
    md(entity, "year"),
    isBook && md(entity, "pages") ? `${md(entity, "pages")} pages` : null,
    md(entity, "runtime") ? `${md(entity, "runtime")} min` : null,
    isShow ? md(entity, "network") : null,
    isShow ? md(entity, "air_status") : null,
    ...kindFacts(entity),
  ].filter(Boolean) as string[]
  const genres = (md(entity, "genres") as string[] | undefined) ?? []

  const bar = (
    <TopBar back={<BackLink to={back[0]} label={back[1]} />}>
      <HistoryButton entityId={entity.id} />
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button className={barButton} title="More" aria-label="More">
            <MoreHorizontal />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem variant="destructive" onSelect={remove}>
            <Trash2 />
            Move to trash
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </TopBar>
  )

  const done = info.doneVerb.toLowerCase()
  const rows: HistoryRow[] = [
    ...backlinkRows(backlinks, openEntity),
    { key: "added", date: entity.created_at, icon: Plus, text: `Added to your ${info.plural.toLowerCase()}` },
  ]
  const page = typeof props.current_page === "number" ? props.current_page : 0
  const setPage = (current_page: number) =>
    setProp(
      current_page > 0 && (props.status === "want" || props.status === "dropped" || !props.status)
        ? { current_page, status: "in_progress" }
        : { current_page },
    )
  const reading = isBook && props.status !== "done" && (props.status === "in_progress" || page > 0)
  const overview = typeof md(entity, "overview") === "string" ? plainText(md(entity, "overview") as string) : ""

  return (
    <Page bar={bar}>
      <Detail
        margin={<EntityMargin id={entity.id} />}
        picture={
          <Poster
            src={md(entity, "poster")}
            title={entity.title}
            kind={entity.type}
            className="w-full shadow-md @max-3xl:mx-auto @max-3xl:w-36"
          />
        }
        title={
          <div className="@max-3xl:text-center">
            <textarea
              rows={1}
              value={title}
              aria-label="Title"
              onChange={(e) => setTitle(e.target.value.replace(/\n/g, " "))}
              onBlur={() => title.trim() && title !== entity.title && update.mutate({ id: entity.id, title })}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault()
                  e.currentTarget.blur()
                }
              }}
              className="field-sizing-content w-full resize-none bg-transparent font-serif text-[2.9rem] leading-[1.02] font-medium tracking-tight text-balance italic outline-none max-md:text-[32px] @max-3xl:text-center"
            />
            {facts.length > 0 && <div className="mt-1 text-sm text-muted-foreground">{facts.join(" · ")}</div>}
            {genres.length > 0 && (
              <div className="mt-3 flex flex-wrap gap-1 @max-3xl:justify-center">
                {genres.map((g) => (
                  <span key={g} className="rounded-full border px-2 py-0.5 text-xs text-muted-foreground">
                    {g}
                  </span>
                ))}
              </div>
            )}
          </div>
        }
        rail={
          <>
            <StatusPicker
              className="w-full"
              value={props.status}
              options={statusesFor(entity.type)}
              onChange={(status) => setProp({ status })}
            />
            {entity.type === "article" && (
              <Button asChild className="w-full">
                <Link to="/library/$id/read" params={{ id: entity.id }}>
                  <BookOpen /> Read it
                </Link>
              </Button>
            )}
            {!isShow && props.status !== "done" && (
              <LogViewingButton ids={[entity.id]} label={`Mark ${done}`} main={entity.type !== "article"} />
            )}
            <ExternalLinks entity={entity} />
          </>
        }
      >
        {reading && <PageProgress page={props.current_page} pages={md(entity, "pages")} onChange={setPage} />}
        <Facts className={cn(reading && "mt-4")}>
          {isBook && !reading && props.status !== "done" && <PageCell pages={md(entity, "pages")} onChange={setPage} />}
        </Facts>

        {overview && <Clamp text={overview} className="mt-5" />}

        <div className="mt-4 flex items-center gap-2 text-sm">
          <span className="text-xs text-muted-foreground">Tags</span>
          <TagEditor entity={entity} className="min-h-8 flex-1" onSaved={() => qc.invalidateQueries({ queryKey: libraryKeys.all })} />
        </div>

        {isShow && <Episodes show={entity} />}
        {entity.type === "album" && <Tracklist entity={entity} />}

        <Section title="Your notes" className="mt-10">
          <EntityNotes entity={entity} short placeholder={`Your thoughts on ${entity.title}…  Type [[ to link anything.`} />
        </Section>

        <History rows={rows} className="mt-10" />
        <WorkLinks entity={entity} />
        {entity.metadata_source && <Attribution className="mt-10" source={entity.metadata_source} />}
      </Detail>
    </Page>
  )
}
