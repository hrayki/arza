export function pickFiles({ accept, folder }: { accept?: string; folder?: boolean } = {}): Promise<File[]> {
  const input = document.createElement("input")
  input.type = "file"
  input.multiple = true
  if (accept) input.accept = accept
  if (folder) input.webkitdirectory = true
  return new Promise((resolve) => {
    input.addEventListener("change", () => resolve([...(input.files ?? [])]))
    input.addEventListener("cancel", () => resolve([]))
    input.click()
  })
}
