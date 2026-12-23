import { useEffect, useState } from "react"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Input } from "@/components/ui/input"

type Ask = {
  title: string
  body?: string
  action?: string
  destructive?: boolean
  field?: { label?: string; initial?: string; type?: "text" | "number"; expect?: string }
  choices?: Choice[]
  resolve: (answer: string | null) => void
}

type Choice = { label: string; value: string; destructive?: boolean }

let show: ((a: Ask) => void) | null = null

export function confirmAction(title: string, opts: { body?: string; action?: string; destructive?: boolean } = {}): Promise<boolean> {
  return new Promise((resolve) => {
    if (!show) return resolve(window.confirm(title))
    show({ title, ...opts, resolve: (a) => resolve(a !== null) })
  })
}

export function askValue(
  title: string,
  { action, body, destructive, ...field }: NonNullable<Ask["field"]> & { action?: string; body?: string; destructive?: boolean } = {},
): Promise<string | null> {
  return new Promise((resolve) => {
    if (!show) return resolve(window.prompt(title, field.initial))
    show({ title, body, destructive, action: action ?? "OK", field, resolve })
  })
}

export function askWhich(title: string, { body, choices }: { body?: string; choices: Choice[] }): Promise<string | null> {
  return new Promise((resolve) => {
    if (!show) return resolve(null)
    show({ title, body, choices, resolve })
  })
}

export function Dialogs() {
  const [ask, setAsk] = useState<Ask | null>(null)
  const [value, setValue] = useState("")
  useEffect(() => {
    show = (a) => {
      setValue(a.field?.initial ?? "")
      setAsk(a)
    }
    return () => {
      show = null
    }
  }, [])
  const close = (answer: string | null) => {
    ask?.resolve(answer)
    setAsk(null)
  }
  const blocked = ask?.field?.expect !== undefined && value.trim().toLowerCase() !== ask.field.expect.toLowerCase()
  return (
    <AlertDialog open={!!ask} onOpenChange={(open) => !open && close(null)}>
      {ask && (
        <AlertDialogContent>
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (!blocked) close(ask.field ? value : "")
            }}
          >
            <AlertDialogHeader>
              <AlertDialogTitle>{ask.title}</AlertDialogTitle>
              {ask.body && <AlertDialogDescription>{ask.body}</AlertDialogDescription>}
            </AlertDialogHeader>
            {ask.field && (
              <div className="mt-4 flex flex-col gap-1.5">
                {ask.field.label && (
                  <label htmlFor="ask-value" className="text-sm font-medium">
                    {ask.field.label}
                  </label>
                )}
                <Input
                  id="ask-value"
                  autoComplete="off"
                  autoFocus
                  type={ask.field.type ?? "text"}
                  aria-label={ask.field.label ?? ask.title}
                  value={value}
                  onChange={(e) => setValue(e.target.value)}
                />
              </div>
            )}
            <AlertDialogFooter className="mt-5 max-sm:[&>*]:h-11">
              <AlertDialogCancel type="button">Cancel</AlertDialogCancel>
              {ask.choices ? (
                ask.choices.map((c, i) => (
                  <AlertDialogAction
                    key={c.value}
                    type="button"
                    variant={c.destructive ? "destructive" : i === ask.choices!.length - 1 ? "default" : "outline"}
                    onClick={(e) => {
                      e.preventDefault()
                      close(c.value)
                    }}
                  >
                    {c.label}
                  </AlertDialogAction>
                ))
              ) : (
                <AlertDialogAction
                  type="button"
                  variant={ask.destructive ? "destructive" : "default"}
                  disabled={blocked}
                  onClick={(e) => {
                    e.preventDefault()
                    close(ask.field ? value : "")
                  }}
                >
                  {ask.action ?? "Continue"}
                </AlertDialogAction>
              )}
            </AlertDialogFooter>
          </form>
        </AlertDialogContent>
      )}
    </AlertDialog>
  )
}
