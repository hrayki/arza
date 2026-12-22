import { Check, Loader2 } from "lucide-react"
import { useMemo, useState } from "react"
import { toast } from "sonner"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { cn, plural } from "@/lib/utils"
import { useBookEditions, useSetBookEdition } from "./api"
import { Poster } from "./bits"
import { Unanswered } from "./unanswered"

const enoughToFind = 6

export function Editions({ bookId, current, onClose }: { bookId: string; current?: string; onClose: () => void }) {
  const { data: editions = [], isLoading, error, isFetching, refetch } = useBookEditions(bookId, true)
  const choose = useSetBookEdition()
  const [words, setWords] = useState("")
  const shown = useMemo(() => {
    const looked = words.toLowerCase().split(/\s+/).filter(Boolean)
    const said = (ed: (typeof editions)[number]) =>
      [ed.title, ed.publisher, ed.published, ed.format, ed.isbn, ed.pages].filter(Boolean).join(" ").toLowerCase()
    return editions
      .filter((ed) => looked.every((word) => said(ed).includes(word)))
      .sort((a, b) => Number(b.id === current) - Number(a.id === current))
  }, [editions, words, current])

  const pick = (editionId: string) =>
    choose.mutate(
      { id: bookId, editionId },
      {
        onSuccess: (book) => {
          toast.success("Edition changed", {
            description: book.type === "book" && book.metadata.pages ? plural(book.metadata.pages, "page") : undefined,
          })
          onClose()
        },
      },
    )

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Which edition do you have?</DialogTitle>
          <DialogDescription>Its cover and its number of pages are used from then on.</DialogDescription>
        </DialogHeader>
        {isLoading ? (
          <p className="flex items-center gap-2 py-6 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" /> Asking Open Library…
          </p>
        ) : error ? (
          <Unanswered error={error} source="Open Library" trying={isFetching} onAgain={() => void refetch()} />
        ) : editions.length === 0 ? (
          <p className="py-6 text-sm text-muted-foreground">Open Library knows no other edition.</p>
        ) : (
          <>
            {editions.length > enoughToFind && (
              <Input
                autoFocus
                aria-label="Find an edition"
                placeholder="Find a year, publisher or ISBN"
                value={words}
                onChange={(e) => setWords(e.target.value)}
              />
            )}
            <div className="-mx-2 grid max-h-[min(60vh,34rem)] content-start overflow-y-auto sm:grid-cols-2">
              {shown.map((ed) => {
                const mine = ed.id === current
                return (
                  <button
                    key={ed.id}
                    disabled={choose.isPending || mine}
                    aria-pressed={mine}
                    onClick={() => pick(ed.id)}
                    className="flex min-w-0 items-start gap-3 rounded-md p-2 text-left hover:bg-accent/60"
                  >
                    <Poster src={ed.cover} title={ed.title} kind="book" className="w-14 shrink-0 shadow-sm" />
                    <span className="min-w-0 flex-1 text-[13px] leading-4.5 text-muted-foreground">
                      <span className="line-clamp-2 text-[14px] leading-5 font-medium text-foreground">{ed.title}</span>
                      <span className="block truncate">{[ed.published, ed.publisher].filter(Boolean).join(" · ")}</span>
                      <span className="block truncate">
                        {[ed.format, ed.pages && plural(ed.pages, "page")].filter(Boolean).join(" · ")}
                      </span>
                      {mine && (
                        <span className={cn("mt-0.5 flex items-center gap-1 font-medium text-(--indigo)")}>
                          <Check className="size-3.5" /> Yours
                        </span>
                      )}
                    </span>
                  </button>
                )
              })}
              {shown.length === 0 && <p className="p-2 text-sm text-muted-foreground">None like that.</p>}
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
