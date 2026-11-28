import { useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { Check, ChefHat, CookingPot, ExternalLink, Pencil, Plus, Trash2, Utensils } from "lucide-react"
import { format, parseISO } from "date-fns"
import { Fragment, useEffect, useMemo, useState } from "react"
import { toast } from "sonner"
import { ApiError, type Entity, type EntitySummary } from "@/api/client"
import { useBelongsTo } from "@/components/places"
import { useBacklinks, useDeleteEntity, useEntity, useUpdateEntity } from "@/api/hooks"
import { Detail, Fact, Facts, History, type HistoryRow } from "@/components/detail"
import { BackLink, BarButton, inlineField, Page, Section, TopBar } from "@/components/page"
import { Button } from "@/components/ui/button"
import { SegmentedControl, Select } from "@/components/ui/select"
import { Markdown } from "./markdown"
import { EntityNotes } from "@/features/editor/entity-notes"
import { EntityMargin, HistoryButton } from "@/features/history/history-button"
import { useOpenEntity } from "@/lib/open-entity"
import { typeIcon, typeName } from "@/lib/type-icon"
import { cn } from "@/lib/utils"
import { RecipeCover } from "./collection-page"
import { COLLECTIONS, formatMinutes, isCollection, type CollectionKind, type FieldSpec } from "./kinds"
import { LogRecipeDialog, RecipeFood } from "@/features/health/recipe-food"

export function CollectionEntity({ id }: { id: string }) {
  const { data: e, error } = useEntity(id)
  if (error instanceof ApiError && error.status === 404) {
    return <div className="p-10 text-sm text-muted-foreground">This no longer exists (or was deleted).</div>
  }
  if (!e) return null
  if (!isCollection(e.type)) return <div className="p-10 text-sm text-muted-foreground">Not a person or place.</div>
  return <Item key={e.id} e={e} kind={e.type} />
}

function Item({ e, kind }: { e: Entity; kind: CollectionKind }) {
  const K = COLLECTIONS[kind]
  useBelongsTo("/food")
  const qc = useQueryClient()
  const navigate = useNavigate()
  const update = useUpdateEntity()
  const remove = useDeleteEntity()
  const [title, setTitle] = useState(e.title)
  useEffect(() => setTitle(e.title), [e.title])
  const props = e.properties as Record<string, unknown>
  const [logging, setLogging] = useState<"cooked" | "serving" | null>(null)

  const set = (key: string, value: unknown) =>
    update.mutate(
      { id: e.id, properties: { [key]: value === "" ? null : value } },
      {
        onSuccess: () => qc.invalidateQueries({ queryKey: ["library"] }),
      },
    )
  const saveTitle = () => {
    const t = title.trim()
    if (t && t !== e.title) update.mutate({ id: e.id, title: t }, { onSuccess: () => qc.invalidateQueries({ queryKey: ["library"] }) })
    else setTitle(e.title)
  }
  const image = typeof props.image === "string" ? props.image : undefined
  const { data: backlinks = [] } = useBacklinks(e.id)
  const openEntity = useOpenEntity()
  const rows: HistoryRow[] = [
    ...backlinkRows(backlinks, openEntity),
    { key: "added", date: e.created_at, icon: Plus, text: `Added to your ${K.plural.toLowerCase()}` },
  ]
  const fields = useFields(K.fields, props)
  const input = (f: FieldSpec) => <FieldInput f={f} value={props[f.key]} onChange={(v) => set(f.key, v)} />
  const inStrip = (f: FieldSpec) => recipeStrip.includes(f.key)

  const bar = (
    <TopBar back={<BackLink to="/food" search={{ tab: "recipes" }} label="Food" />}>
      <HistoryButton entityId={e.id} />
      <BarButton
        icon={<Trash2 />}
        label="Move to the trash"
        showLabel={false}
        className="hover:text-destructive"
        onClick={() =>
          remove.mutate(e, {
            onSuccess: () => {
              toast.success("Moved to the trash")
              qc.invalidateQueries({ queryKey: ["library"] })
              navigate({ to: "/food", search: { tab: "recipes" } })
            },
          })
        }
      />
    </TopBar>
  )

  const notes = <EntityNotes entity={e} placeholder="Ingredients, steps and your tweaks…  Type [[ to link." />

  return (
    <Page bar={bar}>
      <Detail
        margin={<EntityMargin id={e.id} />}
        picture={<RecipeCover image={image} title={e.title} className="aspect-[4/3] w-full rounded-xl @max-3xl:aspect-[2/1]" />}
        title={
          <div className="@max-3xl:text-center">
            <input
              value={title}
              aria-label="Name"
              onChange={(ev) => setTitle(ev.target.value)}
              onBlur={saveTitle}
              onKeyDown={(ev) => ev.key === "Enter" && (ev.currentTarget as HTMLInputElement).blur()}
              placeholder={K.newPlaceholder}
              className="w-full bg-transparent font-serif text-[2.6rem] leading-[1.05] font-medium tracking-tight outline-none max-md:text-[32px] @max-3xl:text-center"
            />
          </div>
        }
        rail={
          <>
            <Button asChild className="w-full">
              <Link to="/food/cook/$id" params={{ id: e.id }} title="Cook it step by step, with timers">
                <CookingPot /> Cook
              </Link>
            </Button>
            <div className="grid gap-2 @max-3xl:grid-cols-2">
              <Button variant="outline" size="sm" onClick={() => setLogging("serving")} title="Log what you ate of it">
                <Utensils /> Log a serving
              </Button>
              <Button variant="outline" size="sm" onClick={() => setLogging("cooked")} title="Record that you cooked it today">
                <ChefHat /> Made it
              </Button>
            </div>
            <LogRecipeDialog e={e} cooked={logging === "cooked"} open={logging !== null} onOpenChange={(o) => !o && setLogging(null)} />
            <FieldList fields={fields.visible.filter((f) => !inStrip(f))} render={input} stacked />
            <FieldChips fields={fields.rest} onShow={fields.show} />
          </>
        }
      >
        <Facts>
          {fields.visible.filter(inStrip).map((f) => (
            <Fact key={f.key} label={f.label}>
              <div className="-mx-2 -my-1 font-normal">{input(f)}</div>
            </Fact>
          ))}
        </Facts>
        <RecipeText e={e} editor={notes} />
        <RecipeFood e={e} />
        <History rows={rows} className="mt-10" />
      </Detail>
    </Page>
  )
}

const recipeStrip = ["prep_minutes", "cook_minutes", "total_minutes", "times_made", "last_made"]

/** What links to a thing, as rows of its history, by its title and kind. */
export function backlinkRows(backlinks: EntitySummary[], open: (e: EntitySummary) => void): HistoryRow[] {
  return backlinks.map((b) => ({
    key: b.id,
    date: b.updated_at,
    icon: typeIcon(b.type),
    text: b.title || "Untitled",
    note: typeName(b.type),
    onOpen: () => open(b),
  }))
}

const listMarker = /^\s*(?:[-*+•]|\d+[.)])\s+/
const amount =
  /^((?:\d+(?:[.,/]\d+)?|[¼½¾⅓⅔⅛])(?:\s*(?:-|–|to)\s*\d+(?:[.,/]\d+)?)?(?:\s?(?:kg|mg|g|ml|cl|dl|l|tsp|tbsp|cups?|oz|lbs?|cloves?|cans?|pinch|bunch|slices?|sprigs?)(?![a-z]))?)\s+(.+)$/i

function splitRecipe(body: string) {
  const lines = body.split("\n")
  const start = lines.findIndex((l) => /^#{1,4}\s*ingredient/i.test(l.trim()))
  if (start < 0) return null
  let end = lines.findIndex((l, i) => i > start && /^#{1,4}\s/.test(l.trim()))
  if (end < 0) end = lines.length
  const ingredients = lines
    .slice(start + 1, end)
    .map((l) => l.trim())
    .filter(Boolean)
  const method = [...lines.slice(0, start), ...lines.slice(end)].join("\n").trim()
  return ingredients.length && method ? { ingredients, method } : null
}

/** A recipe's text to cook from: its ingredients beside the method (tabs where there's no room), with Edit for the text itself. */
function RecipeText({ e, editor }: { e: Entity; editor: React.ReactNode }) {
  const parts = useMemo(() => splitRecipe(e.body ?? ""), [e.body])
  const [editing, setEditing] = useState(false)
  const [tab, setTab] = useState<"ingredients" | "method">("ingredients")
  if (!parts || editing)
    return (
      <Section
        title="Recipe"
        className="mt-8"
        action={
          parts && (
            <button onClick={() => setEditing(false)} className="flex items-center gap-1 rounded-[3px] px-1.5 py-1 hover:text-foreground">
              <Check className="size-3.5" /> Done
            </button>
          )
        }
      >
        {editor}
      </Section>
    )
  return (
    <section data-tab={tab} className="group relative mt-8 text-[15px]">
      <div className="mb-3 flex items-center gap-2 @lg:absolute @lg:top-0 @lg:right-0 @lg:mb-0">
        <SegmentedControl
          size="sm"
          className="@lg:hidden"
          value={tab}
          onChange={setTab}
          options={[
            { value: "ingredients", label: "Ingredients" },
            { value: "method", label: "Method" },
          ]}
        />
        <button
          onClick={() => setEditing(true)}
          className="ml-auto flex items-center gap-1 rounded-[3px] px-1.5 py-1 text-xs text-muted-foreground hover:text-foreground"
        >
          <Pencil className="size-3.5" /> Edit
        </button>
      </div>
      <div className="grid gap-x-10 @lg:grid-cols-[15rem_minmax(0,1fr)]">
        <div className="@max-lg:group-data-[tab=method]:hidden">
          <h2 className="mb-2 text-[1.12em] font-semibold @max-lg:hidden">Ingredients</h2>
          <ul className="leading-snug">
            {parts.ingredients.map((line, i) => {
              if (!listMarker.test(line))
                return (
                  <li key={i} className="mt-4 mb-1 text-xs font-semibold text-muted-foreground first:mt-0">
                    {line.replace(/[*_#:]/g, "").trim()}
                  </li>
                )
              const text = line.replace(listMarker, "").replace(/\*\*(.+?)\*\*/g, "$1")
              const m = amount.exec(text)
              return (
                <li key={i} className="border-b py-1.5 last:border-0">
                  {m ? (
                    <>
                      <span className="font-semibold tabular-nums">{m[1]}</span> {m[2]}
                    </>
                  ) : (
                    text
                  )}
                </li>
              )
            })}
          </ul>
        </div>
        <div className="min-w-0 @max-lg:group-data-[tab=ingredients]:hidden [&_.chat-markdown>:first-child]:mt-0! @lg:[&_.chat-markdown>:first-child]:pr-14">
          <Markdown text={parts.method} size="text-[15px]" />
        </div>
      </div>
    </section>
  )
}

const inputCls = inlineField

function FieldInput({ f, value, onChange }: { f: FieldSpec; value: unknown; onChange: (v: unknown) => void }) {
  const str = typeof value === "string" ? value : ""
  switch (f.kind) {
    case "enum":
      return (
        <Select
          value={str}
          onChange={onChange}
          options={f.options.map((o) => ({ value: o.id, label: o.label }))}
          placeholder="Empty"
          clearLabel="Empty"
          variant="ghost"
          size="sm"
          className="text-sm max-md:text-base"
          aria-label={f.label}
        />
      )
    case "minutes":
    case "count":
      return (
        <TextInput
          value={typeof value === "number" ? String(value) : ""}
          placeholder={f.kind === "minutes" ? "Minutes" : "A number"}
          display={f.kind === "minutes" ? formatMinutes(value) : undefined}
          onChange={(v) => {
            if (v === "") return onChange(null)
            const n = Number(v)
            if (Number.isInteger(n) && n >= 0) onChange(n)
            else toast.error("Enter a whole number")
          }}
        />
      )
    case "date":
      return <DateInput value={str} onChange={onChange} />
    default:
      return <TextInput value={str} placeholder={f.placeholder} href={str && f.href ? f.href(str) : undefined} onChange={onChange} />
  }
}

function DateInput({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const [editing, setEditing] = useState(false)
  if (!editing) {
    return (
      <button onClick={() => setEditing(true)} className={cn(inputCls, "text-left", !value && "text-muted-foreground/50")}>
        {value ? format(parseISO(value), "d MMM yyyy") : "Empty"}
      </button>
    )
  }
  return (
    <input
      type="date"
      value={value}
      autoFocus
      onBlur={() => setEditing(false)}
      onChange={(e) => onChange(e.target.value)}
      className={inputCls + " w-auto"}
    />
  )
}

function TextInput({
  value,
  placeholder,
  href,
  display,
  onChange,
}: {
  value: string
  placeholder?: string
  href?: string
  display?: string
  onChange: (v: string) => void
}) {
  const [draft, setDraft] = useState(value)
  const [focused, setFocused] = useState(false)
  useEffect(() => setDraft(value), [value])
  return (
    <div className="group flex items-center gap-1">
      <input
        value={focused || !display ? draft : display}
        placeholder={focused ? placeholder : "Empty"}
        onFocus={() => setFocused(true)}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={() => {
          setFocused(false)
          if (draft.trim() !== value) onChange(draft.trim())
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter") e.currentTarget.blur()
          if (e.key === "Escape") (setDraft(value), e.currentTarget.blur())
        }}
        className={inputCls}
      />
      {href && (
        <a
          href={href}
          target="_blank"
          rel="noreferrer"
          className="shrink-0 rounded-[3px] p-1 text-muted-foreground opacity-0 group-hover:opacity-100 hover:text-foreground"
        >
          <ExternalLink className="size-3.5" />
        </a>
      )}
    </div>
  )
}

function useFields(fields: readonly FieldSpec[], props: Record<string, unknown>) {
  const [shown, setShown] = useState<string[]>([])
  const filled = (f: FieldSpec) => {
    const v = props[f.key]
    return v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && v.length === 0)
  }
  const none = !fields.some(filled)
  const visible = fields.filter((f) => none || filled(f) || shown.includes(f.key))
  return { visible, rest: fields.filter((f) => !visible.includes(f)), show: (key: string) => setShown((s) => [...s, key]) }
}

// The filled-in details; beside a page (stacked) each label sits over its value on a wide screen.
function FieldList({
  fields,
  render,
  stacked,
  className,
}: {
  fields: FieldSpec[]
  render: (f: FieldSpec) => React.ReactNode
  stacked?: boolean
  className?: string
}) {
  if (fields.length === 0) return null
  return (
    <dl
      className={cn(
        "grid grid-cols-[7rem_minmax(0,1fr)] items-center gap-x-4 gap-y-1",
        stacked ? "@3xl:grid-cols-1 @3xl:gap-y-0" : "md:grid-cols-[8rem_minmax(0,1fr)]",
        className,
      )}
    >
      {fields.map((f) => (
        <Fragment key={f.key}>
          <dt className={cn("py-1.5 text-sm text-muted-foreground max-md:text-base", stacked && "@3xl:pt-2 @3xl:pb-0 @3xl:text-xs")}>
            {f.label}
          </dt>
          <dd className="-ml-2 min-w-0 py-0.5">{render(f)}</dd>
        </Fragment>
      ))}
    </dl>
  )
}

// The details not filled in yet, as small buttons to add one, so a page isn't a column of "Empty".
function FieldChips({ fields, onShow, className }: { fields: FieldSpec[]; onShow: (key: string) => void; className?: string }) {
  if (fields.length === 0) return null
  return (
    <div className={cn("flex flex-wrap gap-1.5", className)}>
      {fields.map((f) => (
        <button
          key={f.key}
          onClick={() => onShow(f.key)}
          className="flex items-center gap-1 rounded-full border border-dashed px-2.5 py-0.5 text-xs text-muted-foreground hover:border-solid hover:text-foreground"
        >
          <Plus className="size-3" /> {f.label}
        </button>
      ))}
    </div>
  )
}
