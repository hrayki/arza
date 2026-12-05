import { lazy, Suspense, type ComponentProps } from "react"

const load = () => import("./markdown-editor")
const Editor = lazy(() => load().then((m) => ({ default: m.MarkdownEditor })))

export const preloadEditor = () => void load().catch(() => {})

export function LazyMarkdownEditor(props: ComponentProps<typeof Editor>) {
  return (
    <Suspense
      fallback={
        <div className="min-h-[50vh] pt-1 text-[16px] leading-[1.7] whitespace-pre-wrap">
          {props.initialValue || <span className="text-muted-foreground">{props.placeholder}</span>}
        </div>
      }
    >
      <Editor {...props} />
    </Suspense>
  )
}
