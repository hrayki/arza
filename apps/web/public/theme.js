// The page's theme before it paints (lib/theme.ts keeps it after): a file, not inline, so the CSP allows only this site's scripts.
try {
  const t = localStorage.getItem("arza.theme")
  const dark = t === "dark" || (t !== "light" && matchMedia("(prefers-color-scheme: dark)").matches)
  document.documentElement.classList.toggle("dark", dark)
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) meta.content = dark ? "#15120f" : "#faf6ee"
} catch {}
