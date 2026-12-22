import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router"
import { Copy, FolderPlus, Heart, Images, MoreHorizontal, Trash2, Upload } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { ApiError } from "@/api/client"
import { useEntity, useUpdateEntity } from "@/api/hooks"
import type { FileFolderEntity, PhotoAlbum, PhotoItem } from "@/api/schema"
import { askValue } from "@/components/confirm"
import { HideOrDelete } from "@/components/item-menu"
import { Crumbs, Page, PageHeader, Section, SectionTitle } from "@/components/page"
import type { PageAct } from "@/components/page-acts"
import { Missing } from "@/components/route-error"
import { Sideways } from "@/components/sideways"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { dropdownParts } from "@/components/ui/menu-parts"
import { pickedFromInput, thumbUrl } from "@/features/files/api"
import { useUpload } from "@/features/files/uploads"
import { yearsAgo } from "@/lib/dates"
import { useDocumentTitle } from "@/lib/document-title"
import { useKeptScroll } from "@/lib/kept-scroll"
import { useOverlay } from "@/lib/overlay"
import { pickFiles } from "@/lib/pick-files"
import { useRemove } from "@/lib/remove"
import { plural } from "@/lib/utils"
import { useAlbums, useLoosePhotos, useNewAlbum, useOnThisDay, usePhotoDuplicates, usePhotosMeta, useTrashPhotos } from "./api"
import { PhotoTile } from "./photo-tile"
import { PhotoTimeline } from "./photo-timeline"
import { Thumb } from "./thumb"
import { PhotoViewer } from "./viewer"

export type PhotosView = "favourites" | "albums" | "loose" | "duplicates"

const SAP = "var(--sap)"

const isPicture = (f: File) => /^(image|video)\//.test(f.type) || /\.(heic|heif)$/i.test(f.name)

function usePhotosActs(folder: string | undefined): PageAct[] {
  const upload = useUpload(folder)
  const create = useNewAlbum()
  const navigate = useNavigate()
  if (!folder) return []
  return [
    {
      key: "photos",
      label: "Upload photos",
      icon: Upload,
      color: SAP,
      run: () =>
        void pickFiles({ accept: "image/*,video/*,.heic,.heif" }).then((files) => upload(pickedFromInput(files.filter(isPicture)))),
    },
    {
      key: "album",
      label: "New album",
      icon: FolderPlus,
      color: SAP,
      run: async () => {
        const title = (await askValue("New album", { label: "Name", action: "Create" }))?.trim()
        if (title)
          create.mutate({ title, parent: folder }, { onSuccess: ({ id }) => void navigate({ to: "/photos/albums/$id", params: { id } }) })
      },
    },
  ]
}

export function PhotosPage() {
  const { show } = useSearch({ from: "/app/photos" })
  const navigate = useNavigate()
  const scroller = useKeptScroll()
  const folder = usePhotosMeta().data?.root_id
  const acts = usePhotosActs(folder)
  return (
    <Page key={show ?? "all"} scroller={scroller}>
      <PageHeader
        title={
          show === "loose" ? (
            <Crumbs above={[{ key: "albums", title: "Albums", to: "/photos", search: { show: "albums" } }]} title="In no album" />
          ) : (
            "Photos"
          )
        }
        tabs={
          show === "loose"
            ? undefined
            : {
                value: show ?? "all",
                onChange: (to: PhotosView | "all") => void navigate({ to: "/photos", search: to === "all" ? {} : { show: to } }),
                options: [
                  ["all", "All"],
                  ["favourites", "Favourites"],
                  ["albums", "Albums"],
                  ["duplicates", "Duplicates"],
                ],
              }
        }
        acts={acts}
      />
      <Shown show={show} upload={acts[0]} album={acts[1]} />
    </Page>
  )
}

function Shown({ show, upload, album }: { show?: PhotosView; upload?: PageAct; album?: PageAct }) {
  switch (show) {
    case "favourites":
      return (
        <PhotoTimeline
          view={{ favourite: true }}
          empty={
            <Teach icon={Heart} title="No favourites yet">
              Open a photo and press its heart, or select a few and favourite them together.
            </Teach>
          }
        />
      )
    case "albums":
      return <Albums fresh={album} />
    case "loose":
      return (
        <PhotoTimeline view={{ loose: true }} empty={<p className="text-[15px] text-muted-foreground">Every photo is in an album.</p>} />
      )
    case "duplicates":
      return <Duplicates />
    default:
      return (
        <>
          <OnThisDay />
          <PhotoTimeline
            view={{}}
            empty={
              <Teach icon={Images} title="No photos yet" act={upload}>
                Arza sorts your photos and videos by the day they were taken. Pictures you put in the Photos folder of Files show here too.
              </Teach>
            }
          />
        </>
      )
  }
}

export function PhotoAlbumPage() {
  const { id } = useParams({ from: "/app/photos/albums/$id" })
  const { data: album, error } = useEntity(id)
  const scroller = useKeptScroll()
  const every = usePhotosMeta().data?.albums ?? []
  const acts = usePhotosActs(id)
  useDocumentTitle(album?.title)
  if ((error instanceof ApiError && error.status === 404) || (album && album.type !== "file_folder"))
    return (
      <Page>
        <Missing what="album" to="/photos" place="Photos" />
      </Page>
    )
  const above: PhotoAlbum[] = []
  for (let up = every.find((a) => a.id === album?.parent_id); up && above.length < 20; up = every.find((a) => a.id === up?.parent_id))
    above.unshift(up)
  const inside = every.filter((a) => a.parent_id === id)
  return (
    <Page key={id} scroller={scroller}>
      <PageHeader
        title={
          <Crumbs
            above={[
              { key: "albums", title: "Albums", to: "/photos", search: { show: "albums" } },
              ...above.map((a) => ({ key: a.id, title: a.title, to: "/photos/albums/$id" as const, params: { id: a.id } })),
            ]}
            title={album?.title ?? ""}
          />
        }
        acts={acts}
        tools={album && <AlbumMenu album={album} />}
      />
      {inside.length > 0 && <AlbumGrid albums={inside} />}
      <PhotoTimeline
        view={{ album_id: id }}
        empty={
          inside.length === 0 && (
            <Teach icon={Images} title="Nothing in this album yet" act={acts[0]}>
              Upload photos into it, or select some among all your photos and move them here.
            </Teach>
          )
        }
      />
    </Page>
  )
}

function AlbumMenu({ album }: { album: FileFolderEntity }) {
  const update = useUpdateEntity()
  const navigate = useNavigate()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label="More for this album" title="More for this album" className="size-8 max-md:size-11">
          <MoreHorizontal className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem
          onSelect={async () => {
            const title = (await askValue("Rename album", { initial: album.title, label: "Name", action: "Rename" }))?.trim()
            if (title && title !== album.title) update.mutate({ id: album.id, title })
          }}
        >
          Rename
        </DropdownMenuItem>
        <HideOrDelete parts={dropdownParts} item={album} gone={() => void navigate({ to: "/photos", search: { show: "albums" } })} />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function Albums({ fresh }: { fresh?: PageAct }) {
  const { data } = useAlbums()
  const { data: loose } = useLoosePhotos(true)
  if (!data) return null
  if (!data.albums.length && !loose?.total)
    return (
      <Teach icon={Images} title="No albums yet" act={fresh}>
        An album is a folder in Photos. Make one, then move photos into it.
      </Teach>
    )
  return <AlbumGrid albums={data.albums} loose={loose?.total ? { count: loose.total, cover: loose.photos.at(0) } : undefined} />
}

function AlbumGrid({ albums, loose }: { albums: PhotoAlbum[]; loose?: { count: number; cover?: PhotoItem } }) {
  return (
    <ul className="mb-6 grid grid-cols-[repeat(auto-fill,minmax(168px,1fr))] gap-x-4 gap-y-6 max-md:grid-cols-2 max-md:gap-x-3">
      {albums.map((a) => (
        <li key={a.id} className="min-w-0">
          <Link to="/photos/albums/$id" params={{ id: a.id }} className="group block">
            <AlbumFace title={a.title} count={a.count} cover={a.cover_id && { id: a.cover_id, version: a.cover_version }} />
          </Link>
        </li>
      ))}
      {loose && (
        <li className="min-w-0">
          <Link to="/photos" search={{ show: "loose" }} className="group block">
            <AlbumFace title="In no album" count={loose.count} cover={loose.cover} />
          </Link>
        </li>
      )}
    </ul>
  )
}

function AlbumFace({ title, count, cover }: { title: string; count: number; cover?: { id: string; version?: string } | "" }) {
  return (
    <>
      <span className="flex aspect-square w-full items-center justify-center overflow-hidden rounded-xl bg-muted">
        {cover ? (
          <img src={thumbUrl(cover)} alt="" loading="lazy" className="size-full object-cover" />
        ) : (
          <Images className="size-8 text-muted-foreground" />
        )}
      </span>
      <span className="mt-2 block truncate font-serif text-[18px] leading-6 font-medium group-hover:underline">{title}</span>
      <span className="block text-[13px] text-muted-foreground tabular-nums">{plural(count, "photo")}</span>
    </>
  )
}

function OnThisDay() {
  const { data: memories = [] } = useOnThisDay()
  const overlay = useOverlay()
  const [open, setOpen] = useState({ year: 0, index: 0 })
  if (!memories.length) return null
  const now = new Date().getFullYear()
  const shown = memories.find((m) => m.year === open.year)?.photos ?? []
  return (
    <Section title="On this day" className="mb-2">
      <Sideways className="gap-3">
        {memories.map((m) => (
          <button
            key={m.year}
            onClick={() => {
              setOpen({ year: m.year, index: 0 })
              overlay.show()
            }}
            className="relative h-48 w-40 shrink-0 overflow-hidden rounded-xl text-left max-md:h-40 max-md:w-32"
          >
            {m.photos[0] && <Thumb photo={m.photos[0]} className="size-full object-cover" />}
            <span className="absolute inset-x-0 bottom-0 bg-linear-to-t from-black/75 to-transparent p-3 pt-10 text-white">
              <span className="block font-serif text-[18px] leading-6 font-medium">{yearsAgo(m.year, now)}</span>
              <span className="text-[13px]">{plural(m.photos.length, "photo")}</span>
            </span>
          </button>
        ))}
      </Sideways>
      {overlay.shown && shown.length > 0 && (
        <PhotoViewer photos={shown} index={open.index} onIndex={(index) => setOpen({ ...open, index })} onClose={overlay.hide} />
      )}
    </Section>
  )
}

function Duplicates() {
  const { data: groups, isLoading } = usePhotoDuplicates(true)
  const remove = useRemove()
  const trash = useTrashPhotos()
  const overlay = useOverlay()
  const [open, setOpen] = useState({ group: 0, index: 0 })
  const viewed = overlay.shown ? groups?.[open.group]?.photos : undefined

  if (isLoading) return <p className="text-[15px] text-muted-foreground">Comparing your photos…</p>
  if (!groups?.length)
    return (
      <Teach icon={Copy} title="No duplicates">
        When you have the same photo twice, or almost the same, they show here side by side so you can keep the best one.
      </Teach>
    )
  return (
    <div className="divide-y">
      {groups.map((g, gi) => (
        <section key={g.photos[0].id} className="py-6 first:pt-0">
          <SectionTitle
            note={plural(g.photos.length, "photo")}
            action={
              <Button
                size="sm"
                variant="outline"
                disabled={trash.isPending}
                onClick={() => trash.mutate(g.photos.slice(1), { onSuccess: () => void toast.success(`Kept ${g.photos[0].title}`) })}
              >
                <Trash2 className="size-3.5" /> Keep the best, delete {plural(g.photos.length - 1, "other")}
              </Button>
            }
          >
            {g.reason === "exact" ? "The same photo" : "Almost the same"}
          </SectionTitle>
          <ul className="flex flex-wrap gap-4 max-md:gap-3">
            {g.photos.map((p, pi) => (
              <li key={p.id} className="w-48 max-md:w-[calc(50%-0.375rem)]">
                <div className="aspect-square">
                  <PhotoTile
                    photo={p}
                    onOpen={() => {
                      setOpen({ group: gi, index: pi })
                      overlay.show()
                    }}
                  />
                </div>
                <div className="mt-1 flex items-center gap-1">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-[14px] leading-5">{p.title}</p>
                    <p className="text-[13px] text-muted-foreground tabular-nums">
                      {[pi === 0 && "Best", p.width && p.height && `${p.width} × ${p.height}`].filter(Boolean).join(" · ")}
                    </p>
                  </div>
                  <button
                    aria-label={`Delete ${p.title}`}
                    title="Delete"
                    onClick={() => void remove({ ...p, type: "file" })}
                    className="flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-destructive max-md:size-11"
                  >
                    <Trash2 className="size-4" />
                  </button>
                </div>
              </li>
            ))}
          </ul>
        </section>
      ))}
      {viewed && <PhotoViewer photos={viewed} index={open.index} onIndex={(index) => setOpen({ ...open, index })} onClose={overlay.hide} />}
    </div>
  )
}
