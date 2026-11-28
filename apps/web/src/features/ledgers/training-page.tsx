import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Plus } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { Card, Page, PageHeader } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { fmtNumber, todayISO } from "@/lib/format"

export function TrainingPage() {
  const qc = useQueryClient()
  const [workoutTitle, setWorkoutTitle] = useState("")
  const [weight, setWeight] = useState("")

  const { data } = useQuery({
    queryKey: ["training-summary"],
    queryFn: () => unwrap(api.GET("/api/v1/training/summary")),
  })

  const logWorkout = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/entities", {
          body: { type: "workout", title: workoutTitle.trim(), properties: { date: todayISO() } },
        }),
      ),
    onSuccess: () => {
      setWorkoutTitle("")
      toast.success("Workout logged")
      void qc.invalidateQueries({ queryKey: ["training-summary"] })
    },
  })

  const logWeight = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/entities", {
          body: { type: "measurement", title: `Weight ${todayISO()}`, properties: { date: todayISO(), weight: Number(weight) } },
        }),
      ),
    onSuccess: () => {
      setWeight("")
      toast.success("Measurement saved")
      void qc.invalidateQueries({ queryKey: ["training-summary"] })
    },
  })

  return (
    <Page>
      <PageHeader title="Training & body" description="Workouts, routines, measurements and Health Connect daily data." />

      <div className="mb-6 grid gap-4 sm:grid-cols-3">
        <Card>
          <p className="text-xs text-muted-foreground">Workouts this week</p>
          <p className="mt-1 font-serif text-[40px] leading-none font-medium text-madder tabular-nums">{data?.workouts_this_week ?? 0}</p>
        </Card>
        <Card>
          <p className="text-xs text-muted-foreground">Weekly volume</p>
          <p className="mt-1 font-serif text-[40px] leading-none font-medium tabular-nums">{fmtNumber(data?.volume_this_week, 0)} kg</p>
        </Card>
        <Card>
          <p className="text-xs text-muted-foreground">Latest weight</p>
          <p className="mt-1 font-serif text-[40px] leading-none font-medium tabular-nums">
            {data?.latest_weight ? `${fmtNumber(data.latest_weight, 1)} kg` : "—"}
          </p>
        </Card>
      </div>

      <div className="mb-6 grid gap-4 md:grid-cols-2">
        <Card title="Quick log workout">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (workoutTitle.trim()) logWorkout.mutate()
            }}
            className="flex gap-2"
          >
            <Input value={workoutTitle} onChange={(e) => setWorkoutTitle(e.target.value)} placeholder="e.g. Push day" />
            <Button type="submit" disabled={!workoutTitle.trim() || logWorkout.isPending}>
              <Plus className="size-4" />
              Log
            </Button>
          </form>
        </Card>

        <Card title="Log body weight">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (Number(weight) > 0) logWeight.mutate()
            }}
            className="flex gap-2"
          >
            <Input type="number" step="0.1" value={weight} onChange={(e) => setWeight(e.target.value)} placeholder="kg" />
            <Button type="submit" disabled={!weight || logWeight.isPending}>
              Save
            </Button>
          </form>
        </Card>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card title="Recent workouts">
          {(data?.recent_workouts?.length ?? 0) === 0 ? (
            <p className="text-sm text-muted-foreground">No workouts logged yet.</p>
          ) : (
            <div className="divide-y">
              {data!.recent_workouts!.map((w) => (
                <div key={w.id} className="flex items-center justify-between py-2.5 text-sm">
                  <span className="font-medium">{w.title}</span>
                  <span className="text-xs text-muted-foreground tabular-nums">{String(w.properties?.date ?? "")}</span>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card title="Daily health (Health Connect)">
          {(data?.recent_health?.length ?? 0) === 0 ? (
            <p className="text-sm text-muted-foreground">Connect Health Connect in the Android app to sync steps and sleep.</p>
          ) : (
            <div className="divide-y">
              {data!.recent_health!.map((h) => (
                <div key={h.id} className="flex items-center justify-between py-2.5 text-sm">
                  <span className="tabular-nums">{String(h.properties?.date ?? "")}</span>
                  <span className="text-xs text-muted-foreground tabular-nums">
                    {fmtNumber(Number(h.properties?.steps ?? 0), 0)} steps · {fmtNumber(Number(h.properties?.sleep_minutes ?? 0) / 60, 1)}h
                    sleep
                  </span>
                </div>
              ))}
            </div>
          )}
        </Card>
      </div>
    </Page>
  )
}
