import { lazy, Suspense, type ComponentProps } from "react"
import { cn } from "@/lib/utils"

const load = () => import("./markdown-editor")
const Editor = lazy(() => load().then((m) => ({ default: m.MarkdownEditor })))

export const preloadEditor = () => void load().catch(() => {})

export function LazyMarkdownEditor(props: ComponentProps<typeof Editor>) {
  return (
    <Suspense
      fallback={
        <div className={cn("pt-1 text-[16px] leading-[1.7] whitespace-pre-wrap", props.short ? "min-h-24 pb-6" : "min-h-[50vh]")}>
          {props.initialValue || <span className="text-muted-foreground">{props.placeholder}</span>}
        </div>
      }
    >
      <Editor {...props} />
    </Suspense>
  )
}
