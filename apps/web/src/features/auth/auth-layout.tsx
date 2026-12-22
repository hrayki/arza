import { Link } from "@tanstack/react-router"
import { useEffect, type ReactNode } from "react"
import { Seal } from "@/components/seal"

export function AuthLayout({ title, children, footer }: { title: string; children?: ReactNode; footer?: ReactNode }) {
  useEffect(() => {
    document.title = title
  }, [title])
  return (
    <div className="flex min-h-full bg-background">
      <div className="relative flex w-[42%] shrink-0 flex-col justify-end overflow-hidden bg-seal p-12 text-seal-gold max-lg:hidden">
        <Seal plain className="absolute top-1/2 left-1/2 size-[130vh] -translate-1/2 opacity-[0.13]" />
        <Link to="/" className="relative font-serif text-[64px] leading-none font-medium tracking-tight">
          Arza
        </Link>
        <p className="relative mt-3 font-serif text-[20px] leading-7">Everything you keep, in one place of your own.</p>
      </div>
      <main className="flex min-w-0 flex-1 flex-col items-center px-4 pt-[max(3rem,16dvh)] pb-12">
        <div className="flex w-full max-w-sm flex-col gap-5">
          <div className="flex flex-col items-center gap-3 pb-2">
            <Link to="/" aria-label="Arza home" className="lg:hidden">
              <Seal className="size-14 drop-shadow-[0_6px_12px_rgb(102_2_60/0.28)]" />
            </Link>
            <h1 className="text-center font-serif text-[32px] leading-9 font-medium tracking-tight text-balance">{title}</h1>
          </div>
          {children}
          {footer && <p className="text-center text-sm text-pretty text-muted-foreground">{footer}</p>}
        </div>
      </main>
    </div>
  )
}
