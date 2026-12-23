import { Check, Copy } from "lucide-react"
import { createContext, useContext, useEffect, useState, type ReactNode } from "react"
import { SectionTitle } from "@/components/page"
import { Button } from "@/components/ui/button"
import { settingParts, settingRows, type SettingId, type SettingPart } from "./rows"

export const Found = createContext<readonly { id: SettingId }[]>(settingRows)

const labelOf = (id: SettingId) => settingRows.find((row) => row.id === id)?.label

export function Part({ id, children }: { id: SettingPart; children: ReactNode }) {
  const found = useContext(Found)
  if (!settingRows.some((row) => row.part === id && found.some((f) => f.id === row.id))) return null
  return (
    <section
      data-part=""
      className="gap-x-10 lg:grid lg:grid-cols-[13rem_minmax(0,44rem)] [[data-part]+&]:mt-9 [[data-part]+&]:border-t [[data-part]+&]:pt-7 max-md:[[data-part]+&]:mt-6 max-md:[[data-part]+&]:pt-6"
    >
      <SectionTitle className="mb-2">{settingParts.find((part) => part.id === id)?.title}</SectionTitle>
      <div className="divide-y">{children}</div>
    </section>
  )
}

export function Row({
  id,
  label = labelOf(id),
  detail,
  action,
  children,
}: {
  id: SettingId
  label?: ReactNode
  detail?: ReactNode
  action?: ReactNode
  children?: ReactNode
}) {
  const found = useContext(Found)
  if (!found.some((row) => row.id === id)) return null
  return (
    <div data-setting={id} className="scroll-my-24 py-3.5 first:pt-0.5 last:pb-0">
      <Side action={action}>
        <div className="text-[15px]">{label}</div>
        {detail && <div className="mt-0.5 text-[13px] text-pretty text-muted-foreground">{detail}</div>}
      </Side>
      {children && <div className="mt-3">{children}</div>}
    </div>
  )
}

export function Side({ action, children }: { action?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex min-h-8 flex-wrap items-center justify-between gap-x-6 gap-y-2.5">
      <div className="min-w-0 flex-1 basis-40">{children}</div>
      {action && <div className="flex shrink-0 items-center gap-2">{action}</div>}
    </div>
  )
}

export function CopyBox({ label, value }: { label: string; value: string }) {
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    if (!copied) return
    const t = setTimeout(() => setCopied(false), 1500)
    return () => clearTimeout(t)
  }, [copied])
  return (
    <div className="flex items-start gap-2 rounded-md border bg-card py-1 pr-1 pl-3">
      <pre className="min-w-0 flex-1 py-1.5 font-mono text-[13px] leading-5 break-all whitespace-pre-wrap" aria-label={label}>
        {value}
      </pre>
      <Button size="sm" variant="ghost" onClick={() => void navigator.clipboard.writeText(value).then(() => setCopied(true))}>
        {copied ? <Check /> : <Copy />}
        {copied ? "Copied" : "Copy"}
      </Button>
    </div>
  )
}
