function canParse(address: string | URL, base?: string | URL) {
  try {
    return Boolean(new URL(address, base))
  } catch {
    return false
  }
}

if (!("canParse" in URL)) Object.assign(URL, { canParse })
