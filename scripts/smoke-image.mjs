import { execFileSync } from "node:child_process"
import { readFileSync } from "node:fs"
import path from "node:path"

const image = process.argv[2]
if (!image) throw new Error("Usage: node scripts/smoke-image.mjs IMAGE")
const root = path.dirname(import.meta.dirname)
const spoken = "lighthouse keeper"

const docker = (...args) => execFileSync("docker", args, { encoding: "utf8" }).trim()

async function until(what, seconds, ask) {
  const giveUp = Date.now() + seconds * 1000
  for (;;) {
    const got = await ask()
    if (got) return got
    if (Date.now() > giveUp) throw new Error(`Waited ${seconds} s for ${what}`)
    await new Promise((wake) => setTimeout(wake, 200))
  }
}

function pdf(text) {
  const page = `BT /F1 24 Tf 72 700 Td (${text}) Tj ET`
  const objects = [
    "<< /Type /Catalog /Pages 2 0 R >>",
    "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
    `<< /Length ${page.length} >>\nstream\n${page}\nendstream`,
    "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
  ]
  let out = "%PDF-1.4\n"
  const at = objects.map((body, i) => {
    const start = out.length
    out += `${i + 1} 0 obj\n${body}\nendobj\n`
    return start
  })
  const table = out.length
  out += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n${at.map((n) => `${String(n).padStart(10, "0")} 00000 n \n`).join("")}`
  return Buffer.from(`${out}trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${table}\n%%EOF\n`)
}

function wav(seconds) {
  const rate = 8000
  const samples = Buffer.alloc(rate * seconds * 2)
  for (let i = 0; i < rate * seconds; i++) samples.writeInt16LE(Math.round(8000 * Math.sin((i * 2 * Math.PI * 440) / rate)), i * 2)
  const header = Buffer.alloc(44)
  header.write("RIFF")
  header.writeUInt32LE(36 + samples.length, 4)
  header.write("WAVEfmt ", 8)
  header.writeUInt32LE(16, 16)
  header.writeUInt16LE(1, 20)
  header.writeUInt16LE(1, 22)
  header.writeUInt32LE(rate, 24)
  header.writeUInt32LE(rate * 2, 28)
  header.writeUInt16LE(2, 32)
  header.writeUInt16LE(16, 34)
  header.write("data", 36)
  header.writeUInt32LE(samples.length, 40)
  return Buffer.concat([header, samples])
}

const started = performance.now()
const container = docker("run", "--detach", "--publish", "127.0.0.1::8080", image)
try {
  const url = `http://${docker("port", container, "8080").split("\n")[0]}`
  const logs = () => execFileSync("sh", ["-c", 'docker logs "$1" 2>&1', "sh", container], { encoding: "utf8" })
  await until("/healthz", 30, () =>
    fetch(`${url}/healthz`).then(
      (res) => res.ok,
      () => false,
    ),
  )

  const token = logs().match(/\/join\/(\S+)/)?.[1]
  if (!token) throw new Error("The log has no setup link")
  const joined = await fetch(`${url}/api/v1/auth/invite/accept`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ token, username: "owner", password: "arza-smoke-password" }),
  })
  if (!joined.ok) throw new Error(`Creating the account answered ${joined.status}: ${await joined.text()}`)
  const headers = { Cookie: joined.headers.getSetCookie()[0].split(";")[0] }
  const get = async (where) => {
    const res = await fetch(url + where, { headers })
    if (!res.ok) throw new Error(`${where} answered ${res.status}: ${await res.text()}`)
    return res
  }

  const upload = async (name, type, data) => {
    const form = new FormData()
    form.append("file", new Blob([data], { type }), name)
    const res = await fetch(`${url}/api/v1/files/upload`, { method: "POST", headers, body: form })
    if (!res.ok) throw new Error(`Uploading ${name} answered ${res.status}: ${await res.text()}`)
    return (await res.json()).entity.id
  }
  const picture = await upload("phone.heic", "image/heic", readFileSync(path.join(root, "apps/api/internal/files/testdata/phone.heic")))
  const document = await upload("story.pdf", "application/pdf", pdf(`The ${spoken} wrote every night`))
  const recording = await upload("tone.wav", "audio/wav", wav(2))

  const details = async (id) => (await (await get(`/api/v1/entities/${id}`)).json()).entity.metadata
  await until("the HEIC picture's thumbnail", 20, async () => (await details(picture)).thumb)
  const thumbnail = Buffer.from(await (await get(`/api/v1/files/${picture}/thumb`)).arrayBuffer())
  if (thumbnail.readUInt16BE(0) !== 0xffd8) throw new Error("The HEIC picture's thumbnail isn't a JPEG")
  await until("the PDF's text in search", 20, async () => {
    const found = await (await get(`/api/v1/search?q=${encodeURIComponent(spoken)}`)).json()
    return found.some((item) => item.id === document)
  })
  const duration = await until("the recording's duration", 20, async () => (await details(recording)).duration)
  if (Math.abs(duration - 2) > 0.1) throw new Error(`The 2 s recording is ${duration} s long`)

  docker("stop", "-t", "60", container)
  const code = docker("inspect", "--format", "{{.State.ExitCode}}", container)
  if (code !== "0") throw new Error(`The container ended with code ${code} when it was stopped`)
  console.log(
    `The image works: thumbnail, text and duration are right, and it stopped cleanly (${((performance.now() - started) / 1000).toFixed(1)} s)`,
  )
} catch (err) {
  console.error(execFileSync("sh", ["-c", 'docker logs --tail 50 "$1" 2>&1', "sh", container], { encoding: "utf8" }))
  throw err
} finally {
  docker("rm", "--force", "--volumes", container)
}
