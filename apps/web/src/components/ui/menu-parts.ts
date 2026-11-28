import * as C from "./context-menu"
import * as D from "./dropdown-menu"

export type MenuParts = {
  Item: typeof D.DropdownMenuItem
  Separator: typeof D.DropdownMenuSeparator
  Sub: typeof D.DropdownMenuSub
  SubTrigger: typeof D.DropdownMenuSubTrigger
  SubContent: typeof D.DropdownMenuSubContent
}

export const dropdownParts: MenuParts = {
  Item: D.DropdownMenuItem,
  Separator: D.DropdownMenuSeparator,
  Sub: D.DropdownMenuSub,
  SubTrigger: D.DropdownMenuSubTrigger,
  SubContent: D.DropdownMenuSubContent,
}

export const contextParts = {
  Item: C.ContextMenuItem,
  Separator: C.ContextMenuSeparator,
  Sub: C.ContextMenuSub,
  SubTrigger: C.ContextMenuSubTrigger,
  SubContent: C.ContextMenuSubContent,
} as unknown as MenuParts
