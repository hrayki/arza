import { useQueryErrorResetBoundary } from "@tanstack/react-query"
import { useRouter, type ErrorComponentProps } from "@tanstack/react-router"
import { AlertTriangle, RotateCw } from "lucide-react"
import { useEffect } from "react"
import { Button } from "@/components/ui/button"
import { isStaleBuild, reloadForNewVersion } from "@/lib/new-version"
import { reportError } from "@/lib/report-error"

export function RouteError({ error, reset }: ErrorComponentProps) {
  const router = useRouter()
  const queries = useQueryErrorResetBoundary()
  const offline = typeof navigator !== "undefined" && !navigator.onLine
  const stale = isStaleBuild(error)
  useEffect(() => {
    if (stale) reloadForNewVersion()
    else if (!offline) reportError(error)
  }, [error, offline, stale])
  return (
    <div className="flex h-full items-center justify-center p-10">
      <div className="max-w-sm text-center">
        <AlertTriangle className="mx-auto size-6 text-amber-500" />
        <h1 className="mt-3 font-semibold">{offline ? "You're offline" : stale ? "Arza was updated" : "This page didn't load"}</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          {offline
            ? "Check your connection and try again."
            : stale
              ? "Reload to use the new version."
              : error instanceof Error
                ? error.message
                : "Something went wrong."}
        </p>
        <Button
          className="mt-4"
          size="sm"
          onClick={() => {
            if (stale) return location.reload()
            queries.reset()
            reset()
            router.invalidate()
          }}
        >
          <RotateCw className="size-3.5" /> Try again
        </Button>
      </div>
    </div>
  )
}
