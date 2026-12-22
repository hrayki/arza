import { Eye, EyeOff } from "lucide-react"
import { useState, type ComponentProps } from "react"
import { Input } from "@/components/ui/input"

export function Password(props: Omit<ComponentProps<typeof Input>, "type" | "className">) {
  const [shown, setShown] = useState(false)
  return (
    <div className="relative">
      <Input {...props} type={shown ? "text" : "password"} autoCapitalize="none" autoCorrect="off" spellCheck={false} className="pr-11" />
      <button
        type="button"
        onClick={() => setShown(!shown)}
        aria-pressed={shown}
        aria-label="Show the password"
        title={shown ? "Hide the password" : "Show the password"}
        className="absolute inset-y-0 right-0 flex w-10 items-center justify-center rounded-md text-muted-foreground hover:text-foreground max-md:w-11"
      >
        {shown ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
      </button>
    </div>
  )
}
