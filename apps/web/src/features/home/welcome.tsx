import { ArrowUpRight, Clapperboard, Newspaper, NotebookPen, Smartphone, Upload, type LucideIcon } from "lucide-react"
import type { ReactNode } from "react"
import { Masthead } from "@/components/page"
import { useStarters } from "@/features/adding/starters"
import { useNewNote } from "@/features/notes/new-note"
import { QuickAdd } from "@/features/tasks/quick-add-field"

const app = "https://github.com/hrayki/arza/releases/latest"

const way = "-mx-3 flex w-[calc(100%+1.5rem)] items-center gap-4 rounded-xl px-3 py-3 text-left hover:bg-accent/60 active:bg-accent"

function Way({ icon: Icon, color, title, children }: { icon: LucideIcon; color: string; title: string; children: ReactNode }) {
  return (
    <>
      <Icon className="size-5.5 shrink-0" strokeWidth={1.6} style={{ color }} />
      <span className="min-w-0 flex-1">
        <span className="block font-serif text-[20px] leading-6 font-medium">{title}</span>
        <span className="mt-0.5 block text-sm text-muted-foreground">{children}</span>
      </span>
    </>
  )
}

export function Welcome({ day }: { day: string }) {
  const { lookUp, pickFiles } = useStarters()
  const newNote = useNewNote()
  return (
    <>
      <Masthead title="Welcome" />
      <p className="max-w-xl font-serif text-[20px] leading-7">
        Arza keeps what you plan, write, read, watch and save in one place, on your own server. Begin with anything. This page fills with
        your day as you go.
      </p>
      <QuickAdd day={day} placeholder="Plan something, like “Call Anna at 15:00”" className="mt-6" />
      <div className="mt-4">
        <button className={way} onClick={() => void newNote()}>
          <Way icon={NotebookPen} color="var(--chart-3)" title="Write a note">
            It saves as you type.
          </Way>
        </button>
        <button className={way} onClick={() => lookUp("article", "")}>
          <Way icon={Newspaper} color="var(--slate)" title="Save a link">
            Arza keeps a copy of the article to read later.
          </Way>
        </button>
        <button className={way} onClick={pickFiles}>
          <Way icon={Upload} color="var(--ochre)" title="Upload files">
            Documents, photos, videos and music. Search reads the words inside them.
          </Way>
        </button>
        <button className={way} onClick={() => lookUp("movie", "")}>
          <Way icon={Clapperboard} color="var(--indigo)" title="Add a book, movie or show">
            Arza remembers where you are in each one.
          </Way>
        </button>
        <a className={way} href={app} target="_blank" rel="noreferrer">
          <Way icon={Smartphone} color="var(--sap)" title="Get the Android app">
            It backs up your camera and brings reminders.
          </Way>
          <ArrowUpRight className="size-4 shrink-0 text-muted-foreground" />
        </a>
      </div>
    </>
  )
}
