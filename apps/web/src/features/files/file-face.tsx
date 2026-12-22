import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Loader2, Lock } from "lucide-react"
import { keys } from "@/api/keys"
import type { FileEntity, FileFolderEntity } from "@/api/schema"
import { listed } from "@/components/page"
import { clock } from "@/lib/clock"
import { moment } from "@/lib/dates"
import { usePicture } from "@/lib/picture"
import { cn } from "@/lib/utils"
import { formatSize, kindOf, readText, thumbUrl } from "./api"
import { FileMenuButton, WithFileMenu } from "./folders"
import { kindColor, KindIcon } from "./kind-icon"

type Shown = { file: FileEntity; all: FileFolderEntity[] }

const colored = (color: string) => ({ backgroundColor: `color-mix(in oklab, ${color} 12%, var(--muted))`, color })

export function FileRow({ file: f, all, place }: Shown & { place?: string }) {
  const { kind = "other", thumb, size, indexed, duration } = f.metadata
  const picture = usePicture(thumb ? thumbUrl(f) : undefined)
  const what = kindOf(f)
  const added = moment(f.created_at)
  return (
    <WithFileMenu file={f} all={all}>
      <div className={cn(listed, "min-h-12 pr-0 max-md:min-h-15")}>
        <Link
          to="/files/$id"
          params={{ id: f.id }}
          draggable={false}
          className="flex min-w-0 flex-1 items-center gap-3 self-stretch max-md:gap-3.5"
        >
          <span
            className="relative flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-md max-md:size-11"
            style={picture.src ? undefined : colored(kindColor[kind])}
          >
            {picture.src ? (
              <img {...picture} alt="" loading="lazy" className="size-full object-cover" />
            ) : (
              <KindIcon kind={kind} className="size-4.5" />
            )}
          </span>
          <span className="min-w-0 flex-1">
            <span className="flex items-center gap-2">
              <span className="truncate text-[15px] group-hover/file:underline">{f.title}</span>
              {f.locked && <Lock aria-label="Hidden from AI" className="size-3.5 shrink-0 text-muted-foreground" />}
              {!indexed && <Loader2 aria-label="Reading the file" className="size-3.5 shrink-0 animate-spin text-muted-foreground" />}
            </span>
            <span className="block truncate text-[13px] leading-5 text-muted-foreground tabular-nums md:hidden">
              {[what, formatSize(size), added, place].filter(Boolean).join(" · ")}
            </span>
          </span>
          <span className="flex shrink-0 text-[13px] text-muted-foreground tabular-nums max-md:hidden">
            {place !== undefined && <span className="w-44 truncate pr-4 max-lg:hidden">{place}</span>}
            <span className="w-20 truncate">{what}</span>
            <span className="w-24 pr-6 text-right">{duration ? clock(duration) : formatSize(size)}</span>
            <span className="w-24">{added}</span>
          </span>
        </Link>
        <FileMenuButton file={f} all={all} />
      </div>
    </WithFileMenu>
  )
}

export function FileTile({ file: f, all }: Shown) {
  const { kind = "other", thumb, indexed, duration, size } = f.metadata
  const { data: textStart } = useQuery({
    queryKey: [...keys.files, "text-start", f.id],
    enabled: kind === "text" && !thumb,
    staleTime: Infinity,
    queryFn: async () => (await readText(f.id, 1600)).slice(0, 400),
  })
  const picture = usePicture(thumb ? thumbUrl(f) : undefined)
  return (
    <WithFileMenu file={f} all={all}>
      <Link to="/files/$id" params={{ id: f.id }} draggable={false} className="block">
        <div className="relative aspect-square overflow-hidden rounded-xl border bg-muted">
          {picture.src ? (
            <img {...picture} alt="" loading="lazy" className="absolute inset-0 size-full object-cover" />
          ) : textStart ? (
            <div className="absolute inset-0 overflow-hidden bg-card p-3 text-[10px] leading-snug whitespace-pre-wrap text-muted-foreground [mask-image:linear-gradient(to_bottom,black_70%,transparent)]">
              {textStart}
            </div>
          ) : (
            <div className="absolute inset-0 flex items-center justify-center" style={colored(kindColor[kind])}>
              <KindIcon kind={kind} className="size-9 opacity-80" />
            </div>
          )}
          {duration ? (
            <span className="absolute right-2 bottom-2 rounded-[3px] bg-black/70 px-1.5 py-0.5 text-[11px] text-white tabular-nums">
              {clock(duration)}
            </span>
          ) : null}
        </div>
        <div className="mt-1.5 truncate pr-7 text-[14px] leading-5 group-hover/file:underline">{f.title}</div>
        <div className="flex items-center gap-1.5 text-[13px] leading-5 text-muted-foreground tabular-nums">
          {!indexed && <Loader2 aria-label="Reading the file" className="size-3 animate-spin" />}
          <span className="truncate">{[kindOf(f), formatSize(size)].filter(Boolean).join(" · ")}</span>
        </div>
      </Link>
      <FileMenuButton file={f} all={all} className="absolute right-0 bottom-1.5 max-md:-right-2 max-md:-bottom-0.5" />
    </WithFileMenu>
  )
}
