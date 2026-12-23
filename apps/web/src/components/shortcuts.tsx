import { places } from "@/components/places"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"

type Shortcut = [keys: string[], does: string]

const groups: { title: string; rows: Shortcut[] }[] = [
  {
    title: "Anywhere",
    rows: [
      [["Ctrl", "K"], "Find anything, or add it"],
      [["Alt", "N"], "New note"],
      [["Ctrl", "\\"], "Fold the list of pages"],
      [["?"], "This list"],
    ],
  },
  { title: "Go to a page", rows: places.map((p) => [["G", p.letter], p.label]) },
  {
    title: "Calendar",
    rows: [
      [["←", "→"], "The month, week or day before or after"],
      [["T"], "Today"],
      [["M", "W", "D", "K"], "Month, week, day, tasks"],
    ],
  },
  {
    title: "Writing",
    rows: [
      [["Ctrl", "B"], "Bold"],
      [["Ctrl", "I"], "Italic"],
      [["Ctrl", "Enter"], "Tick the checkbox, or open the link, under the cursor"],
      [["Ctrl", "F"], "Find in the text"],
      [["Tab"], "Indent, or go to the next cell of a table"],
      [["Esc", "Tab"], "Leave the text"],
    ],
  },
  {
    title: "Photos and music",
    rows: [
      [["←", "→"], "The photo before or after"],
      [["F"], "Favourite"],
      [["Space"], "Play or pause"],
    ],
  },
]

const mac = /Mac|iP(hone|ad)/.test(navigator.platform)
const said = (key: string) => (mac ? key.replace("Ctrl", "⌘").replace("Alt", "⌥") : key)

export function Shortcuts({ onClose }: { onClose: () => void }) {
  return (
    <Dialog open onOpenChange={onClose}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Keyboard</DialogTitle>
          <DialogDescription className="sr-only">What the keys do</DialogDescription>
        </DialogHeader>
        <div className="gap-x-10 sm:columns-2">
          {groups.map(({ title, rows }) => (
            <section key={title} className="mb-6 break-inside-avoid">
              <h3 className="mb-2 font-serif text-[18px] leading-6 font-medium">{title}</h3>
              <dl className="space-y-2 text-[13px]">
                {rows.map(([keys, does]) => (
                  <div key={does} className="flex items-baseline gap-3">
                    <dt className="flex w-28 shrink-0 flex-wrap gap-1">
                      {keys.map((key) => (
                        <kbd key={key} className="rounded-[3px] border bg-card px-1.5 font-sans text-[12px] leading-5 whitespace-nowrap">
                          {said(key)}
                        </kbd>
                      ))}
                    </dt>
                    <dd className="min-w-0 text-muted-foreground">{does}</dd>
                  </div>
                ))}
              </dl>
            </section>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
