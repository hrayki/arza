import { ChevronDown } from "lucide-react"
import { usePageActs } from "@/components/page-acts"
import { headButton, PhoneSheet } from "@/components/phone-sheet"
import { usePageName } from "@/components/places"
import { useWays, type Way } from "./ways"

export function AddSheet({ onClose, onTask }: { onClose: () => void; onTask: () => void }) {
  const here = usePageActs()
  const name = usePageName()
  const ways = useWays(onTask)
  const own = here.map(({ color, ...act }) => ({ ...act, color: color ?? "var(--foreground)" }))
  const others = ways.filter((way) => !own.some((act) => act.key === way.key))
  return (
    <PhoneSheet
      fit
      label="Add"
      onClose={onClose}
      bar={(close) => (
        <div className="flex h-12 items-center px-5 pt-2">
          <span className="font-serif text-[20px] font-medium">{own.length > 0 ? `Add to ${name}` : "Add"}</span>
          <button onClick={close} aria-label="Close" className={headButton + " ml-auto"}>
            <ChevronDown className="size-5" />
          </button>
        </div>
      )}
    >
      <div className="min-h-0 overflow-y-auto px-3 pb-[max(1rem,env(safe-area-inset-bottom))]">
        <Rows ways={own} onDone={onClose} />
        {own.length > 0 && <p className="mt-2 border-t px-2 pt-3 pb-1 text-[13px] text-muted-foreground">Or anything else</p>}
        <Rows ways={others} onDone={onClose} />
      </div>
    </PhoneSheet>
  )
}

function Rows({ ways, onDone }: { ways: Way[]; onDone: () => void }) {
  return (
    <ul>
      {ways.map(({ key, label, icon: Icon, color, run }) => (
        <li key={key}>
          <button
            onClick={() => {
              onDone()
              run()
            }}
            className="flex min-h-12 w-full items-center gap-3.5 rounded-md px-2 text-left text-[16px] active:bg-accent"
          >
            <Icon className="size-5 shrink-0" strokeWidth={1.7} style={{ color }} />
            {label}
          </button>
        </li>
      ))}
    </ul>
  )
}
