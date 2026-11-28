import { useNavigate } from "@tanstack/react-router"
import { formatDistanceToNow } from "date-fns"
import { Bell, Bot, CircleAlert, Eye, EyeOff, FileArchive, HeartPulse, Mail, MonitorOff, Repeat, Sunrise } from "lucide-react"
import { useState } from "react"
import { Dialog, DialogContent, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { cn } from "@/lib/utils"
import { useQuery } from "@tanstack/react-query"
import { api, unwrap } from "@/api/client"
import type { components } from "@/api/schema"

type Notification = components["schemas"]["Notification"]

function useNotifications() {
  return useQuery({ queryKey: ["notifications", "list"], queryFn: async () => (await unwrap(api.GET("/api/v1/notifications"))) ?? [] })
}

/** The bell: a popover beside it, or with sheet a dialog that suits a phone. */
export function NotificationBell({ className, iconClassName, sheet }: { className?: string; iconClassName?: string; sheet?: boolean }) {
  const navigate = useNavigate()
  const { data: items = [] } = useNotifications()
  const [open, setOpen] = useState(false)
  const unread = items.filter((n) => !n.read_at).length

  const go = (n: Notification) => {
    setOpen(false)
    if (n.entity_id && n.kind === "reminder") navigate({ to: "/calendar", search: { task: n.entity_id } })
    else navigate({ to: "/today", search: {} })
  }

  const badge = unread > 0 && (
    <span className="absolute top-0.5 right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-rubric px-1 text-[10px] font-semibold text-white">
      {unread > 9 ? "9+" : unread}
    </span>
  )
  const list = (
    <>
      <div className="flex items-center border-b px-3 py-2 max-md:px-4 max-md:py-3">
        <span className="text-sm font-medium">Notifications</span>
      </div>
      <div className="max-h-96 overflow-y-auto py-1 max-md:max-h-[75dvh]">
        {items.length === 0 ? (
          <p className="px-3 py-6 text-center text-sm text-muted-foreground">Nothing yet. Reminders show up here.</p>
        ) : (
          items.map((n) => <Row key={n.id} n={n} onClick={() => go(n)} />)
        )}
      </div>
    </>
  )

  if (sheet) {
    return (
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogTrigger asChild>
          <button
            title={unread ? `${unread} unread` : "Notifications"}
            aria-label="Notifications"
            className={cn(className, open && "text-foreground")}
          >
            <Bell className={iconClassName} />
            {badge}
          </button>
        </DialogTrigger>
        <DialogContent className="gap-0 p-0 max-sm:pb-[env(safe-area-inset-bottom)]">
          <DialogTitle className="sr-only">Notifications</DialogTitle>
          {list}
        </DialogContent>
      </Dialog>
    )
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button title={unread ? `${unread} unread` : "Notifications"} aria-label="Notifications" className={className}>
          <Bell className={iconClassName} />
          {badge}
        </button>
      </PopoverTrigger>
      <PopoverContent align="end" collisionPadding={8} className="w-80 max-w-[calc(100vw-1rem)] p-0">
        {list}
      </PopoverContent>
    </Popover>
  )
}

function Row({ n, onClick }: { n: Notification; onClick: () => void }) {
  return (
    <button onClick={onClick} className="flex w-full gap-2.5 px-3 py-2 text-left hover:bg-accent max-md:px-4 max-md:py-3">
      <span className="mt-0.5 shrink-0 text-muted-foreground">
        {n.kind === "brief" ? (
          <Sunrise className="size-3.5 text-amber-500" />
        ) : n.kind === "heartbeat" ? (
          <HeartPulse className="size-3.5 text-rose-500" />
        ) : n.kind === "watch" ? (
          <Eye className="size-3.5 text-emerald-600" />
        ) : n.kind === "watch_failing" ? (
          <EyeOff className="size-3.5 text-amber-500" />
        ) : n.kind === "reminder" ? (
          <Repeat className="size-3.5" />
        ) : n.kind === "email" ? (
          <Mail className="size-3.5 text-sky-500" />
        ) : n.kind.startsWith("export_") ? (
          <FileArchive className={cn("size-3.5", n.kind === "export_failed" && "text-destructive")} />
        ) : n.kind === "device_waiting" ? (
          <MonitorOff className="size-3.5 text-amber-500" />
        ) : n.kind === "agent_failed" || n.kind === "agent_waiting" ? (
          <CircleAlert className={cn("size-3.5", n.kind === "agent_waiting" ? "text-amber-500" : "text-destructive")} />
        ) : (
          <Bot className="size-3.5" />
        )}
      </span>
      <span className="min-w-0 flex-1">
        <span className={cn("block truncate text-[13px] max-md:text-sm", !n.read_at && "font-medium")}>{n.title}</span>
        {n.body && <span className="line-clamp-2 text-xs text-muted-foreground">{n.body}</span>}
        <span className="text-[11px] text-muted-foreground">{formatDistanceToNow(new Date(n.created_at), { addSuffix: true })}</span>
      </span>
      {!n.read_at && <span className="mt-1.5 size-1.5 shrink-0 rounded-full bg-rubric" />}
    </button>
  )
}
