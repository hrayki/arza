import { useQueryErrorResetBoundary } from "@tanstack/react-query"
import { Link, useRouter, type ErrorComponentProps, type LinkProps } from "@tanstack/react-router"
import { RotateCw } from "lucide-react"
import { useEffect, type ReactNode } from "react"
import { Button } from "@/components/ui/button"
import { startPage } from "@/features/auth/use-auth-config"
import { useDocumentTitle } from "@/lib/document-title"
import { isStaleBuild, reloadForNewVersion } from "@/lib/new-version"
import { reportError } from "@/lib/report-error"

function Notice({ title, children, action }: { title: string; children: ReactNode; action: ReactNode }) {
  return (
    <div className="mx-auto max-w-sm px-6 pt-[min(9rem,18dvh)] pb-10 text-center">
      <h1 className="font-serif text-[24px] leading-tight font-medium">{title}</h1>
      <p className="mt-2 text-sm text-muted-foreground">{children}</p>
      <div className="mt-5 flex justify-center gap-2">{action}</div>
    </div>
  )
}

export function Missing({ what, to, place }: { what: string; to: LinkProps["to"]; place: string }) {
  return (
    <Notice
      title={`This ${what} isn't here`}
      action={
        <>
          <Button size="sm" variant="outline" asChild>
            <Link to="/activity">Recent activity</Link>
          </Button>
          <Button size="sm" asChild>
            <Link to={to}>Go to {place}</Link>
          </Button>
        </>
      }
    >
      It may have been deleted. What was deleted lately can be brought back from Recent activity.
    </Notice>
  )
}

export function NotFound() {
  useDocumentTitle("Not found")
  return (
    <Notice
      title="Nothing here"
      action={
        <Button size="sm" asChild>
          <Link to={startPage}>Go to Home</Link>
        </Button>
      }
    >
      There's no page at this address. It may have moved, or the link may be cut short.
    </Notice>
  )
}

export function RouteError({ error, reset }: ErrorComponentProps) {
  const router = useRouter()
  const queries = useQueryErrorResetBoundary()
  const offline = typeof navigator !== "undefined" && !navigator.onLine
  const stale = isStaleBuild(error)
  useEffect(() => {
    if (stale) void reloadForNewVersion()
    else if (!offline) reportError(error)
  }, [error, offline, stale])
  return (
    <Notice
      title={offline ? "You're offline" : stale ? "Arza was updated" : "This page didn't load"}
      action={
        <Button
          size="sm"
          onClick={() => {
            if (stale) return location.reload()
            queries.reset()
            reset()
            void router.invalidate()
          }}
        >
          <RotateCw className="size-3.5" /> Try again
        </Button>
      }
    >
      {offline
        ? "Check your connection and try again."
        : stale
          ? "Reload to use the new version."
          : error instanceof Error
            ? error.message
            : "Something went wrong."}
    </Notice>
  )
}
