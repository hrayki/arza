import { Link } from "@tanstack/react-router"
import { ChevronDown, CircleStop } from "lucide-react"
import { headButton, PhoneSheet } from "@/components/phone-sheet"
import { SectionTitle } from "@/components/page"
import { cn } from "@/lib/utils"
import { Controls, Seek } from "./controls"
import { Cover } from "./covers"
import { stop, usePlayer } from "./player"
import { songCover } from "./songs"
import { UpNext } from "./up-next"

export function NowPlaying({ onClose }: { onClose: () => void }) {
  const { song } = usePlayer()
  if (!song) return null
  const home = song.album_id || song.artist_id || song.id
  return (
    <PhoneSheet
      label="Now playing"
      onClose={onClose}
      bar={(close) => (
        <div className="flex h-13 items-center justify-between px-2 pt-2">
          <button onClick={close} aria-label="Close" className={headButton}>
            <ChevronDown className="size-5" />
          </button>
          <button
            onClick={() => {
              onClose()
              stop()
            }}
            aria-label="Stop the music"
            title="Stop the music"
            className={headButton}
          >
            <CircleStop className="size-5" />
          </button>
        </div>
      )}
    >
      <div className="min-h-0 flex-1 overflow-y-auto px-6 pb-8">
        <Link to="/music/$id" params={{ id: home }} search={{ track: song.id }} onClick={onClose} className="block">
          <Cover src={songCover(song)} name={song.album || song.title} className="mx-auto w-full max-w-80 shadow-lg" />
          <span className="mt-6 block truncate font-serif text-[24px] leading-8 font-medium">{song.title}</span>
          <span className="block truncate text-[15px] text-muted-foreground">{[song.artist, song.album].filter(Boolean).join(" · ")}</span>
        </Link>
        <div className="mt-4">
          <Seek below />
        </div>
        <div className="mt-2">
          <Controls large />
        </div>
        <SectionTitle className={cn("mt-8 mb-1")}>Next</SectionTitle>
        <UpNext />
      </div>
    </PhoneSheet>
  )
}
