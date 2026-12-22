import { useState } from "react"
import { api, unwrap } from "@/api/client"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { footerLink, Sending } from "./auth-form"

export function CodeStep({ challenge, onSignedIn }: { challenge: string; onSignedIn: () => Promise<void> }) {
  const [code, setCode] = useState("")
  const [recovery, setRecovery] = useState(false)
  return (
    <div className="flex flex-col gap-4">
      <Sending
        key={recovery ? "recovery" : "totp"}
        action="Continue"
        busyLabel="Checking…"
        onSend={async () => {
          await unwrap(api.POST("/api/v1/auth/login/totp", { body: { challenge_token: challenge, code } }))
          await onSignedIn()
        }}
      >
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="code">{recovery ? "Recovery code" : "Code from your authenticator app"}</Label>
          <Input
            id="code"
            autoComplete="one-time-code"
            inputMode={recovery ? "text" : "numeric"}
            placeholder={recovery ? "xxxxx-xxxxx" : "123456"}
            autoFocus
            required
            value={code}
            onChange={(e) => setCode(e.target.value)}
          />
        </div>
      </Sending>
      <p className="text-center text-sm">
        <button
          type="button"
          className={footerLink}
          onClick={() => {
            setRecovery(!recovery)
            setCode("")
          }}
        >
          {recovery ? "Use the authenticator app instead" : "Lost your phone? Use a recovery code"}
        </button>
      </p>
    </div>
  )
}
