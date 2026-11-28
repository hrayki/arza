import { useEffect, useState } from "react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"

type Computer = {
  files: boolean
  shell: boolean
  shellProblem?: string
  shellSetup?: boolean
  name: string
  status: string
  error?: string
}

type Bridge = {
  computer: () => Promise<Computer | null>
  setFiles: (on: boolean) => Promise<Computer | null>
  setShell: (on: boolean) => Promise<Computer | null>
  setupSandbox: () => Promise<Computer | null>
  setName: (name: string) => Promise<Computer | null>
  onChange: (f: (state: Computer) => void) => () => void
}

/** Arza's desktop app, when this page runs in it. */
const desktop = (): Bridge | undefined => (window as unknown as { arzaDesktop?: Bridge }).arzaDesktop

const statusText: Record<string, string> = {
  connecting: "Connecting to Arza…",
  online: "Connected",
  "signed out": "Sign in to Arza first",
  removed: "Removed in Arza's settings",
  error: "Can't reach Arza right now; trying again",
}

/** "This computer": what Arza may do on the computer this page runs on, shown only in the desktop app. */
export function ThisComputer() {
  const bridge = desktop()
  const [state, setState] = useState<Computer | null>(null)
  const [name, setName] = useState("")
  const [settingUp, setSettingUp] = useState(false)
  useEffect(() => {
    if (!bridge) return
    void bridge.computer().then((s) => {
      setState(s)
      if (s) setName(s.name)
    })
    return bridge.onChange(setState)
  }, [bridge])
  if (!bridge || !state) return null
  const apply = (next: Computer | null) => {
    if (next?.error) toast.error(next.error)
    if (next) setState(next)
  }
  const status = statusText[state.status]
  return (
    <section>
      <h2 className="text-sm font-semibold">This computer</h2>
      <p className="mt-1 text-sm text-muted-foreground">
        What Arza may do on the computer you're using now, while this app runs. Turning something on asks you to confirm.
        {status && ` · ${status}`}
      </p>
      <div className="mt-3 divide-y rounded-xl border">
        <Row
          title="Files"
          text="Find, read and save to your library any file in your home folder. Keys, passwords, sign-ins, browser profiles and .env files stay out of reach. New files are written freely; replacing one asks you first."
          checked={state.files}
          onChange={async (on) => apply(await bridge.setFiles(on))}
        />
        <Row
          title="Commands"
          text={
            state.shellProblem ??
            "Run commands with your own tools, in a sandbox: they can't read your keys, passwords or sign-ins, change files only in folders you approve, and reach only package registries, git hosts and sites you approve."
          }
          checked={state.shell}
          disabled={(!state.files || !!state.shellProblem) && !state.shell}
          onChange={async (on) => apply(await bridge.setShell(on))}
        >
          {state.shellSetup && (
            <Button
              size="sm"
              variant="outline"
              className="mt-2"
              disabled={settingUp}
              onClick={async () => {
                setSettingUp(true)
                const next = await bridge.setupSandbox()
                setSettingUp(false)
                apply(next)
                if (next && !next.error && !next.shellProblem) toast.success("Commands are ready to turn on")
              }}
            >
              {settingUp ? "Setting up…" : "Set up"}
            </Button>
          )}
        </Row>
        <form
          className="flex items-center gap-3 px-4 py-3"
          onSubmit={async (e) => {
            e.preventDefault()
            apply(await bridge.setName(name))
            toast.success("Saved")
          }}
        >
          <label htmlFor="computer-name" className="text-sm font-medium">
            Its name in Arza
          </label>
          <Input id="computer-name" value={name} maxLength={60} onChange={(e) => setName(e.target.value)} className="h-8 flex-1" />
          <Button size="sm" variant="outline" type="submit" disabled={!name.trim() || name.trim() === state.name}>
            Save
          </Button>
        </form>
      </div>
    </section>
  )
}

export function Row({
  title,
  text,
  checked,
  disabled,
  onChange,
  children,
}: {
  title: string
  text: string
  checked: boolean
  disabled?: boolean
  onChange: (on: boolean) => void
  children?: React.ReactNode
}) {
  return (
    <div className="px-4 py-3">
      <label className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <div className="text-sm font-medium">{title}</div>
          <div className="text-xs text-muted-foreground">{text}</div>
        </div>
        <Switch checked={checked} disabled={disabled} onCheckedChange={onChange} />
      </label>
      {children}
    </div>
  )
}
