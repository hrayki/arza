import { useQueryClient } from "@tanstack/react-query"
import { Link, Navigate, useNavigate, useParams } from "@tanstack/react-router"
import { BookCopy, BookOpen, Check, Loader2, MoreHorizontal, RefreshCw, Trash2 } from "lucide-react"
import { useEffect, useState } from "react"
import { toast } from "sonner"
import { ApiError } from "@/api/client"
import { restoreDeleted, useDeleteEntity, useEntity, useUpdateEntity } from "@/api/hooks"
import { isOneOf } from "@/api/items"
import type { BookChange, TitleEntity } from "@/api/schema"
import { Clamp, Detail, Fact, Facts } from "@/components/detail"
import { EntityLinksSection } from "@/components/entity-links"
import { BackLink, barButton, Page, Tag, TopBar } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { mediaDoors, useBelongsTo } from "@/components/places"
import { cn } from "@/lib/utils"
import { coverOf, statusesFor, useBookEditions, useRefreshMedia, useSetBookEdition } from "./api"
import { Attribution, Poster, StatusPicker } from "./bits"
import { kindInfo, MEDIA_KINDS } from "./kinds"
import { LogViewingButton } from "./title-viewings"
import { Episodes, PodcastEpisodes } from "./title-episodes"
import { ExternalLinks, factsOf, PageCell, PageProgress, plainText, SeriesLine } from "./title-parts"
import { useDocumentTitle } from "@/lib/document-title"

export function TitlePage() {
  const { id } = useParams({ from: "/app/library/$id" })
  const { data: entity, error } = useEntity(id)
  useDocumentTitle(entity?.title)
  const missing = <div className="p-10 text-sm text-muted-foreground">This title doesn’t exist (or was deleted).</div>
  if (error instanceof ApiError && error.status === 404) return missing
  if (!entity) return null
  if (entity.type === "episode" && entity.parent_id) {
    return <Redirect to={entity.parent_id} />
  }
  if (entity.type === "album") return <Navigate to="/music/$id" params={{ id: entity.id }} replace />
  return isOneOf(entity, MEDIA_KINDS) ? <Title key={entity.id} entity={entity} /> : missing
}

function Redirect({ to }: { to: string }) {
  const navigate = useNavigate()
  useEffect(() => {
    navigate({ to: "/library/$id", params: { id: to }, replace: true })
  }, [navigate, to])
  return null
}

function Title({ entity }: { entity: TitleEntity }) {
  const update = useUpdateEntity()
  const del = useDeleteEntity()
  const refreshMedia = useRefreshMedia()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const isShow = entity.type === "show"
  const isPodcast = entity.type === "podcast"
  const isBook = entity.type === "book"
  const isGame = entity.type === "game"
  const info = kindInfo(entity.type)
  const section = mediaDoors.find((d) => d.to === info.path)?.label ?? info.plural
  const { status } = entity.properties
  const [title, setTitle] = useState(entity.title)
  const [pickingEdition, setPickingEdition] = useState(false)
  useBelongsTo(info.path)

  const setProp = (properties: BookChange) => update.mutate({ id: entity.id, properties })

  const remove = async () => {
    await del.mutateAsync(entity)
    navigate({ to: info.path })
    toast(`Deleted “${entity.title}”`, {
      action: {
        label: "Undo",
        onClick: () => void restoreDeleted(qc, entity),
      },
    })
  }

  const facts = factsOf(entity)
  const { genres = [], overview } = entity.metadata

  const bar = (
    <TopBar back={<BackLink to={info.path} label={section} />}>
      {(isShow || isPodcast) && (
        <button
          className={barButton}
          disabled={refreshMedia.isPending}
          title="Check for new episodes"
          aria-label="Refresh episodes"
          onClick={() =>
            refreshMedia.mutate(entity.id, {
              onSuccess: (r) =>
                toast.success(r.added > 0 ? `Added ${r.added} new ${r.added === 1 ? "episode" : "episodes"}` : "Up to date"),
              onError: (e) => toast.error(e instanceof Error ? e.message : "Couldn't refresh"),
            })
          }
        >
          <RefreshCw className={cn(refreshMedia.isPending && "animate-spin")} />
          <span className="max-md:hidden">Refresh</span>
        </button>
      )}
      {isBook && entity.metadata.provider_id && (
        <button className={barButton} title="Choose edition" aria-label="Choose edition" onClick={() => setPickingEdition(true)}>
          <BookCopy />
          <span className="max-md:hidden">Edition</span>
        </button>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button className={barButton} title="More" aria-label="More">
            <MoreHorizontal />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem variant="destructive" onSelect={remove}>
            <Trash2 />
            Delete
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </TopBar>
  )

  const done = info.doneVerb.toLowerCase()
  const page = isBook ? (entity.properties.current_page ?? 0) : 0
  const setPage = (current_page: number) =>
    setProp(current_page > 0 && status !== "in_progress" && status !== "done" ? { current_page, status: "in_progress" } : { current_page })
  const reading = isBook && status !== "done" && (status === "in_progress" || page > 0)
  const about = overview ? plainText(overview) : ""

  return (
    <Page bar={bar}>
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
              className="field-sizing-content w-full resize-none bg-transparent font-serif text-[32px] leading-tight font-medium tracking-tight text-balance italic outline-none max-md:text-[24px] @max-3xl:text-center"
            />
            {facts.length > 0 && <div className="mt-1 text-sm text-muted-foreground">{facts.join(" · ")}</div>}
            {genres.length > 0 && (
              <div className="mt-3 flex flex-wrap gap-1 @max-3xl:justify-center">
                {genres.map((g) => (
                  <Tag key={g}>{g}</Tag>
                ))}
              </div>
            )}
          </div>
        }
        rail={
          <>
            <StatusPicker className="w-full" value={status} options={statusesFor(entity.type)} onChange={(to) => setProp({ status: to })} />
            {entity.type === "article" && (
              <Button asChild className="w-full">
                <Link to="/library/$id/read" params={{ id: entity.id }}>
                  <BookOpen /> Read it
                </Link>
              </Button>
            )}
            {!isShow && entity.type !== "podcast" && status !== "done" && (
              <LogViewingButton ids={[entity.id]} verb={done} main={entity.type !== "article"} />
            )}
            <ExternalLinks entity={entity} />
          </>
        }
      >
        {reading && <PageProgress page={page} pages={entity.metadata.pages} onChange={setPage} />}
        <Facts className={cn(reading && "mt-4")}>
          {isBook && !reading && status !== "done" && <PageCell pages={entity.metadata.pages} onChange={setPage} />}
          {isGame && entity.metadata.publishers && <Fact label="Publisher">{entity.metadata.publishers.join(", ")}</Fact>}
          {isGame && entity.metadata.platforms && <Fact label="Platforms">{entity.metadata.platforms.join(", ")}</Fact>}
        </Facts>

        {about && <Clamp text={about} className="mt-5" />}

        {entity.type !== "article" && <SeriesLine entity={entity} />}
        {isShow && <Episodes showId={entity.id} />}
        {entity.type === "podcast" && <PodcastEpisodes podcastId={entity.id} />}

        <EntityLinksSection entityId={entity.id} className="mt-10" />

        {entity.metadata_source && <Attribution className="mt-10" source={entity.metadata_source} kind={entity.type} />}
      </Detail>
      {isBook && (
        <EditionPickerDialog
          open={pickingEdition}
          onOpenChange={setPickingEdition}
          bookId={entity.id}
          currentEdition={entity.properties.edition_id}
        />
      )}
    </Page>
  )
}

function EditionPickerDialog({
  open,
  onOpenChange,
  bookId,
  currentEdition,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  bookId: string
  currentEdition?: string
}) {
  const { data: editions = [], isLoading } = useBookEditions(bookId, open)
  const choose = useSetBookEdition()
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Choose an edition</DialogTitle>
        </DialogHeader>
        {isLoading ? (
          <div className="flex justify-center py-8">
            <Loader2 className="size-5 animate-spin text-muted-foreground" />
          </div>
        ) : editions.length === 0 ? (
          <p className="py-6 text-center text-sm text-muted-foreground">No editions found on Open Library.</p>
        ) : (
          <div className="max-h-96 divide-y overflow-y-auto rounded-xl border">
            {editions.map((ed) => {
              const selected = currentEdition === ed.id
              const meta = [ed.publisher, ed.published, ed.format, ed.pages ? `${ed.pages} pages` : "", ed.isbn].filter(Boolean).join(" · ")
              return (
                <button
                  key={ed.id}
                  disabled={choose.isPending}
                  onClick={() =>
                    choose.mutate(
                      { id: bookId, editionId: ed.id },
                      {
                        onSuccess: () => {
                          toast.success("Edition updated")
                          onOpenChange(false)
                        },
                        onError: (e) => toast.error(e instanceof Error ? e.message : "Couldn't apply edition"),
                      },
                    )
                  }
                  className="flex w-full items-center gap-3 px-3 py-2.5 text-left hover:bg-accent"
                >
                  <div className="w-10 shrink-0">
                    <Poster src={ed.cover} title={ed.title} kind="book" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-sm font-medium">{ed.title}</div>
                    {meta && <div className="truncate text-xs text-muted-foreground">{meta}</div>}
                  </div>
                  {selected && <Check className="size-4 shrink-0 text-(--indigo)" />}
                </button>
              )
            })}
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
