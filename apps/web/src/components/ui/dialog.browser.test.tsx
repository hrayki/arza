import { act } from "react"
import { createRoot } from "react-dom/client"
import { toast } from "sonner"
import { expect, test } from "vitest"
import { page } from "vitest/browser"
import { Dialog, DialogContent, DialogTitle } from "./dialog"
import { Toaster } from "./sonner"

test("Undo in a message works while a dialog is open, and leaves it open", async () => {
  let undone = 0
  let open = true
  const root = createRoot(document.body.appendChild(document.createElement("div")))
  await act(async () =>
    root.render(
      <>
        <Toaster />
        <Dialog open onOpenChange={(now) => (open = now)}>
          <DialogContent>
            <DialogTitle>A photo</DialogTitle>
          </DialogContent>
        </Dialog>
      </>,
    ),
  )
  act(() => void toast("Deleted", { action: { label: "Undo", onClick: () => undone++ } }))
  await page.getByRole("button", { name: "Undo" }).click()
  expect(undone).toBe(1)
  expect(open).toBe(true)
  await act(async () => root.unmount())
})
