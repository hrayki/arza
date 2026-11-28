import { useQueryErrorResetBoundary } from "@tanstack/react-query"
import { useRouter, type ErrorComponentProps } from "@tanstack/react-router"
import { AlertTriangle, RotateCw } from "lucide-react"
import { Button } from "@/components/ui/button"

export function RouteError({ error, reset }: ErrorComponentProps) {
  const router = useRouter()
  const queries = useQueryErrorResetBoundary()
  return (
    <div className="flex h-full items-center justify-center p-10">
      <div className="max-w-sm text-center">
        <AlertTriangle className="mx-auto size-6 text-vermilion" />
        <h1 className="mt-3 font-serif text-[24px] font-medium">This page did not load</h1>
        <p className="mt-1 text-sm text-muted-foreground">{error instanceof Error ? error.message : "Something went wrong."}</p>
        <Button
          className="mt-4"
          size="sm"
          onClick={() => {
            queries.reset()
            reset()
            void router.invalidate()
          }}
        >
          <RotateCw className="size-3.5" /> Try again
        </Button>
      </div>
    </div>
  )
}
