import { Check, Copy } from "lucide-react"
import { memo, useState, type ReactNode } from "react"
import ReactMarkdown, { defaultUrlTransform, type Components } from "react-markdown"
import remarkGfm from "remark-gfm"
import { fileUrl } from "@/features/files/api"
import { useOpenEntity } from "@/lib/open-entity"

const isEntityLink = (url?: string) => Boolean(url?.startsWith("arza:"))
const urlTransform = (url: string) => (isEntityLink(url) ? url : defaultUrlTransform(url))

const plugins = [remarkGfm]

const components: Components = {
  pre: ({ node, children }) => (
    <div className="group/code relative">
      <pre>{children}</pre>
      <CopyCode text={hastText(node)} />
    </div>
  ),
  img: ({ src, alt }) => <AnswerImage src={typeof src === "string" ? src : ""} alt={alt ?? ""} />,
  a: ({ href, children }) =>
    href && isEntityLink(href) ? (
      <EntityLink id={href.slice(5)}>{children}</EntityLink>
    ) : (
      <a href={href} target="_blank" rel="noreferrer noopener" className="text-link underline-offset-2 hover:underline">
        {children}
      </a>
    ),
}

function EntityLink({ id, children }: { id: string; children: ReactNode }) {
  const openEntity = useOpenEntity()
  return (
    <button onClick={() => openEntity(id)} className="font-medium text-link underline-offset-2 hover:underline">
      {children}
    </button>
  )
}

const Block = memo(function Block({ text }: { text: string }) {
  return (
    <ReactMarkdown remarkPlugins={plugins} urlTransform={urlTransform} components={components}>
      {text}
    </ReactMarkdown>
  )
})

const fenceRe = /^ {0,3}(`{3,}|~{3,})/
const continuesRe = /^(?:[ \t]|(?:[-*+]|\d{1,9}[.)])(?:[ \t]|$))/

function splitBlocks(text: string): string[] {
  if (/^ {0,3}\[[^\]\n]+\]:|\[\^|^ {0,3}</m.test(text)) return [text]
  const blocks: string[] = []
  let start = 0
  let pos = 0
  let fence = ""
  let blank = false
  for (const line of text.split("\n")) {
    const open = fenceRe.exec(line)?.[1]
    if (fence) {
      if (open && open[0] === fence[0] && open.length >= fence.length && line.trim() === open) fence = ""
    } else if (!line.trim()) {
      blank = true
    } else {
      if (blank && pos > start && !continuesRe.test(line)) {
        blocks.push(text.slice(start, pos))
        start = pos
      }
      blank = false
      fence = open ?? ""
    }
    pos += line.length + 1
  }
  blocks.push(text.slice(start))
  return blocks
}

const tableRowRe = /^ {0,3}\|/
const tableRuleRe = /^ {0,3}\|?(?:\s*:?-+:?\s*\|)*\s*:?-+:?\s*\|?\s*$/
const cells = (line: string) => line.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").length

// A table streaming in is only lines of pipes until the line under its header is complete; those lines wait.
function holdTableStart(text: string) {
  const lines = text.split("\n")
  const end = lines.at(-1) === "" ? lines.length - 1 : lines.length
  let start = end
  while (start > 0 && tableRowRe.test(lines[start - 1])) start--
  const run = lines.slice(start, end)
  if (!run.length || run.length > 2) return text
  if (
    run.length === 2 &&
    tableRuleRe.test(run[1]) &&
    cells(run[1]) === cells(run[0]) &&
    (end < lines.length || run[1].trimEnd().endsWith("|"))
  )
    return text
  return lines.slice(0, start).join("\n")
}

export function Markdown({
  text,
  size = "text-[15px]",
  streaming,
  said,
}: {
  text: string
  size?: string
  streaming?: boolean
  said?: boolean
}) {
  const blocks = streaming ? splitBlocks(holdTableStart(text)) : [text]
  return (
    <div className={said ? "chat-markdown said" : `chat-markdown ${size} leading-relaxed`} data-streaming={streaming ? "" : undefined}>
      {blocks.map((b, i) => (
        <Block key={i} text={b} />
      ))}
    </div>
  )
}

/** A picture in an answer: Arza's own (a library file, or one the server keeps) shows; one from anywhere else is only
 * a link, because loading it would tell that site whatever its address carries, and an address can be written by a
 * page or an email the model read (the way data leaks out of AI chats without a click). */
function AnswerImage({ src, alt }: { src: string; alt: string }) {
  if (isEntityLink(src)) return <img src={fileUrl(src.slice(5))} alt={alt} className="max-h-96 rounded-xl" />
  if (src.startsWith("/") && !src.startsWith("//")) return <img src={src} alt={alt} className="max-h-96 rounded-xl" />
  let host = ""
  try {
    host = new URL(src).host
  } catch {
    return null
  }
  return (
    <a href={src} target="_blank" rel="noreferrer noopener" className="text-link underline-offset-2 hover:underline">
      {alt || "Picture"} ({host})
    </a>
  )
}

type HastNode = { type?: string; value?: string; children?: HastNode[] }

function hastText(n?: HastNode): string {
  if (!n) return ""
  if (n.type === "text") return n.value ?? ""
  return (n.children ?? []).map(hastText).join("")
}

function CopyCode({ text }: { text: string }) {
  const [done, setDone] = useState(false)
  return (
    <button
      title="Copy"
      aria-label="Copy code"
      onClick={() =>
        navigator.clipboard.writeText(text.replace(/\n$/, "")).then(() => {
          setDone(true)
          setTimeout(() => setDone(false), 1500)
        })
      }
      className="absolute top-1.5 right-1.5 rounded-md border bg-background p-1 text-muted-foreground opacity-0 transition-opacity group-hover/code:opacity-100 hover:text-foreground"
    >
      {done ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
    </button>
  )
}
