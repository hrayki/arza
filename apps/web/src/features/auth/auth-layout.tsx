import { Link } from "@tanstack/react-router"
import { useEffect, type ReactNode } from "react"
import { Seal } from "@/components/seal"

export function AuthLayout({ title, children, footer }: { title: string; children: ReactNode; footer?: ReactNode }) {
  useEffect(() => {
    document.title = title
  }, [title])
  return (
    <div className="flex min-h-full flex-col items-center justify-center bg-background px-4 py-12">
      <div className="flex w-full max-w-sm flex-col gap-5">
        <div className="flex flex-col items-center gap-3 pb-2">
          <Link to="/" aria-label="Arza home">
            <Seal className="size-14 drop-shadow-[0_6px_12px_rgb(102_2_60/0.28)]" />
          </Link>
          <h1 className="font-serif text-[32px] leading-tight font-medium tracking-tight">{title}</h1>
        </div>
        {children}
        {footer && <p className="text-center text-sm text-muted-foreground">{footer}</p>}
      </div>
    </div>
  )
}
