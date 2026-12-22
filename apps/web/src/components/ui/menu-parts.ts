import type { ComponentProps, ElementType, ReactNode } from "react"
import * as C from "./context-menu"
import * as D from "./dropdown-menu"

type InEither<A extends ElementType, B extends ElementType> = (props: ComponentProps<A> & ComponentProps<B>) => ReactNode

export type MenuParts = {
  Item: InEither<typeof D.DropdownMenuItem, typeof C.ContextMenuItem>
  Separator: InEither<typeof D.DropdownMenuSeparator, typeof C.ContextMenuSeparator>
  Sub: InEither<typeof D.DropdownMenuSub, typeof C.ContextMenuSub>
  SubTrigger: InEither<typeof D.DropdownMenuSubTrigger, typeof C.ContextMenuSubTrigger>
  SubContent: InEither<typeof D.DropdownMenuSubContent, typeof C.ContextMenuSubContent>
}

export const dropdownParts: MenuParts = {
  Item: D.DropdownMenuItem,
  Separator: D.DropdownMenuSeparator,
  Sub: D.DropdownMenuSub,
  SubTrigger: D.DropdownMenuSubTrigger,
  SubContent: D.DropdownMenuSubContent,
}

export const contextParts: MenuParts = {
  Item: C.ContextMenuItem,
  Separator: C.ContextMenuSeparator,
  Sub: C.ContextMenuSub,
  SubTrigger: C.ContextMenuSubTrigger,
  SubContent: C.ContextMenuSubContent,
}
