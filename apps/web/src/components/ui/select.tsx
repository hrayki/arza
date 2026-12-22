import * as React from "react"
import { Check, ChevronDown } from "lucide-react"
import { Select as SelectPrimitive } from "radix-ui"
import { cn } from "@/lib/utils"

type SelectOption<V extends string> = { value: V; label: React.ReactNode }

export function Select<V extends string>({
  value,
  onChange,
  options,
  placeholder = "Choose…",
  clearLabel,
  emptyIsChoice = false,
  size = "default",
  className,
  align = "start",
  phoneIcon,
  "aria-label": ariaLabel,
}: {
  value: V | ""
  onChange: (value: V | "") => void
  options: SelectOption<V>[]
  placeholder?: string
  clearLabel?: string
  emptyIsChoice?: boolean
  size?: "sm" | "default"
  className?: string
  align?: "start" | "end"
  phoneIcon?: React.ReactNode
  "aria-label"?: string
}) {
  const none = "\u0000none"
  return (
    <SelectPrimitive.Root
      value={value === "" ? undefined : value}
      onValueChange={(v) => {
        if (v !== "") onChange(options.find((o) => o.value === v)?.value ?? "")
      }}
    >
      <SelectPrimitive.Trigger
        aria-label={ariaLabel}
        className={cn(
          "inline-flex min-w-0 items-center justify-between gap-1.5 rounded-md text-sm whitespace-nowrap outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50",
          !emptyIsChoice && "data-[placeholder]:text-muted-foreground",
          "border bg-background px-2.5 shadow-xs hover:bg-accent dark:bg-input/30",
          size === "sm" ? "h-8 text-[13px]" : "h-9",
          phoneIcon
            ? "max-md:size-11 max-md:justify-center max-md:border-0 max-md:bg-transparent max-md:shadow-none max-md:dark:bg-transparent"
            : "max-md:h-11",
          className,
        )}
      >
        {phoneIcon && <span className="text-muted-foreground md:hidden">{phoneIcon}</span>}
        <span className={cn("truncate", phoneIcon && "max-md:sr-only")}>
          <SelectPrimitive.Value placeholder={placeholder} />
        </span>
        <ChevronDown className={cn("size-3.5 shrink-0 opacity-50", phoneIcon && "max-md:hidden")} />
      </SelectPrimitive.Trigger>
      <SelectPrimitive.Portal>
        <SelectPrimitive.Content
          position="popper"
          align={align}
          sideOffset={4}
          className="z-50 max-h-[min(24rem,var(--radix-select-content-available-height))] min-w-[var(--radix-select-trigger-width)] overflow-hidden rounded-md border bg-popover p-1 text-popover-foreground shadow-md data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
        >
          <SelectPrimitive.Viewport>
            {clearLabel && <Item value={none}>{clearLabel}</Item>}
            {options.map((o) => (
              <Item key={o.value} value={o.value}>
                {o.label}
              </Item>
            ))}
          </SelectPrimitive.Viewport>
        </SelectPrimitive.Content>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  )
}

function Item({ value, children }: { value: string; children: React.ReactNode }) {
  return (
    <SelectPrimitive.Item
      value={value}
      className="relative flex items-center gap-2 rounded-[3px] py-1.5 pr-8 pl-2 text-sm outline-none select-none max-md:min-h-11 max-md:text-[15px] data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[highlighted]:bg-accent data-[highlighted]:text-accent-foreground"
    >
      <SelectPrimitive.ItemText>{children}</SelectPrimitive.ItemText>
      <SelectPrimitive.ItemIndicator className="absolute right-2 flex items-center">
        <Check className="size-3.5" />
      </SelectPrimitive.ItemIndicator>
    </SelectPrimitive.Item>
  )
}

export function SegmentedControl<T extends string>({
  value,
  onChange,
  options,
  size = "default",
  className,
  "aria-label": label,
}: {
  value: T
  onChange: (value: T) => void
  options: readonly { value: T; label: React.ReactNode; title?: string }[]
  size?: "sm" | "default"
  className?: string
  "aria-label"?: string
}) {
  return (
    <div role="radiogroup" aria-label={label} className={cn("inline-flex shrink-0 items-center rounded-md bg-muted p-0.5", className)}>
      {options.map((o) => (
        <button
          type="button"
          key={o.value}
          role="radio"
          aria-checked={value === o.value}
          title={o.title}
          onClick={() => onChange(o.value)}
          className={cn(
            "relative inline-flex items-center justify-center gap-1.5 rounded-[3px] px-2.5 font-medium whitespace-nowrap text-muted-foreground transition-colors hover:text-foreground max-md:min-w-11 max-md:before:absolute max-md:before:inset-x-0 max-md:before:-inset-y-1 [&_svg]:size-3.5",
            size === "sm" ? "h-6 text-xs max-md:h-9 max-md:text-[13px]" : "h-7 text-[13px] max-md:h-9",
            value === o.value && "bg-background text-foreground shadow-xs dark:bg-accent",
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  )
}
