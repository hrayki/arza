import { useRouterState, useSearch } from "@tanstack/react-router"
import { Search } from "lucide-react"
import { useEffect, useState } from "react"
import { Page, PageHeader } from "@/components/page"
import { Input } from "@/components/ui/input"
import { Account } from "./account-settings"
import { YourAI } from "./ai-settings"
import { Copies } from "./copies-settings"
import { Look } from "./look-settings"
import { Found } from "./row"
import { settingsFor } from "./rows"
import { ServerSettings } from "./server-settings"

export function SettingsPage() {
  const { at } = useSearch({ from: "/app/settings" })
  const visit = useRouterState({ select: (s) => s.location.state.key })
  const [find, setFind] = useState("")
  const found = settingsFor(find)

  useEffect(() => {
    if (!at) return
    const row = document.querySelector(`[data-setting="${at}"]`)
    row?.scrollIntoView({ block: "center" })
    row?.animate(
      [
        { background: "var(--accent)", boxShadow: "0 0 0 0.75rem var(--accent)", borderRadius: "1px" },
        { background: "transparent", boxShadow: "0 0 0 0.75rem transparent", borderRadius: "1px" },
      ],
      { duration: 1800, easing: "ease-in" },
    )
  }, [at, visit])

  const field = (
    <div className="relative w-60 max-md:w-full">
      <Search className="absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground max-md:left-3 max-md:size-4" />
      <Input
        type="search"
        value={find}
        onChange={(e) => setFind(e.target.value)}
        placeholder="Find a setting"
        aria-label="Find a setting"
        className="h-8 bg-card pl-8 max-md:pl-10"
      />
    </div>
  )

  return (
    <Page>
      <PageHeader title="Settings" className="max-md:mb-6 max-md:block max-md:min-h-0 max-md:border-b-0 max-md:pt-2" tools={field} />
      {found.length === 0 && <p className="text-sm text-muted-foreground">No setting by that name.</p>}
      <Found value={found}>
        <Account />
        <Look />
        <YourAI />
        <Copies />
        <ServerSettings />
      </Found>
    </Page>
  )
}
