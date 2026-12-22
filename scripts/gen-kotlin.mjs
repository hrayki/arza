import { readFileSync, writeFileSync } from "node:fs"

const source = "apps/web/src/api/openapi.json"
const target = "apps/android/app/src/main/kotlin/app/arza/data/Schema.kt"
const inRepo = (file) => new URL(`../${file}`, import.meta.url)

const spec = JSON.parse(readFileSync(inRepo(source), "utf8"))
const schemas = spec.components.schemas
const operations = Object.entries(spec.paths).flatMap(([path, methods]) =>
  Object.entries(methods).map(([method, op]) => ({ path, method: method.toUpperCase(), ...op })),
)

const unknown = (what) => {
  throw new Error(`gen-kotlin.mjs can't write ${what} in Kotlin. Teach it, or describe the API another way.`)
}

const reserved = new Set(
  "as break class continue do else false for fun if in interface is null object package return super this throw true try typeof val var when while".split(
    " ",
  ),
)
const upper = (s) => s.replace(/(^|[_-])([a-z0-9])/g, (_match, _start, c) => c.toUpperCase())
const camel = (s) => s.replace(/[_-]([a-z0-9])/g, (_match, c) => c.toUpperCase())
const variable = (key) => (reserved.has(camel(key)) ? `\`${camel(key)}\`` : camel(key))
const serialName = (key) => (camel(key) === key ? "" : `@SerialName("${key}") `)
const doc = (text, indent = "") => (text ? [`${indent}/** ${text.replaceAll("*/", "* /").replace(/\s+/g, " ")} */`] : [])
const separated = (blocks) => blocks.filter((b) => b.length).flatMap((b, i) => (i ? ["", ...b] : b))

const nameOf = (schema) => schema.$ref?.split("/").at(-1)
const isEnum = (name) => Boolean(schemas[name]?.enum)
const isUnion = (name) => Boolean(schemas[name]?.oneOf)
const membersOf = (union) => schemas[union].oneOf.map(nameOf)
const basesOf = (name) => (schemas[name]?.allOf ?? []).map(nameOf).filter(Boolean)
const constant = (schema) => (schema.enum?.length === 1 ? schema.enum[0] : undefined)

function references(value, { through, bases = true }, found = new Set()) {
  if (typeof value !== "object" || value === null) return found
  const name = nameOf(value)
  if (name && !found.has(name)) {
    found.add(name)
    if (through) references(schemas[name], { through, bases }, found)
  }
  for (const [key, part] of Object.entries(value)) {
    references(key === "allOf" && !bases ? part.filter((p) => !p.$ref) : part, { through, bases }, found)
  }
  return found
}

const answered = references(
  operations.map((op) => op.responses),
  { through: true },
)
const named = references([operations, schemas], { bases: false })
const unions = Object.keys(schemas).filter(isUnion)

const isChange = (schema) => schema.anyOf?.length > 2 && schema.anyOf.every(nameOf)
const changes = new Set(
  Object.values(schemas).flatMap((s) => Object.values(s.properties ?? {}).flatMap((p) => (isChange(p) ? p.anyOf.map(nameOf) : []))),
)

function fieldsOf(name) {
  return (schemas[name].allOf ?? [schemas[name]]).flatMap((part) =>
    part.$ref
      ? fieldsOf(nameOf(part))
      : Object.entries(part.properties ?? {}).map(([key, schema]) => ({ key, schema, required: part.required?.includes(key) ?? false })),
  )
}

function typeOf(schema) {
  if (schema.$ref) return nameOf(schema)
  if (schema.oneOf) return smallestUnion(schema.oneOf.map(nameOf))
  if (isChange(schema)) return "JsonObject"
  if (schema.anyOf) return typeOf(schema.anyOf.find((s) => s.type !== "null"))
  const type = [schema.type].flat().find((t) => t !== "null")
  if (!type) return "JsonElement"
  if (type === "string") return "String"
  if (type === "boolean") return "Boolean"
  if (type === "number") return "Double"
  if (type === "integer") return schema.format === "int64" ? "Long" : "Int"
  if (type === "array") return `List<${typeOf(schema.items)}>`
  if (type === "object" && schema.additionalProperties) return `Map<String, ${typeOf(schema.additionalProperties)}>`
  return unknown(JSON.stringify(schema))
}

function smallestUnion(members) {
  const around = unions.filter((u) => members.every((m) => membersOf(u).includes(m)))
  return around.sort((a, b) => membersOf(a).length - membersOf(b).length)[0] ?? unknown(`"one of ${members.join(", ")}" without a name`)
}

const blank = { String: '""', Int: "0", Long: "0", Double: "0.0", Boolean: "false", List: "emptyList()", Map: "emptyMap()" }
const isPlain = (name) => name in schemas && !isEnum(name) && !isUnion(name)

function declare(owner, { schema, required }) {
  const type = typeOf(schema)
  const kind = type.replace(/<.*/, "")
  const nullable = { type: `${type}?`, start: "null" }
  if (!answered.has(owner)) return required ? { type } : nullable
  if (isEnum(type)) return nullable
  if (["List", "Map", "Boolean"].includes(kind) || (required && blank[kind])) return { type, start: blank[kind] }
  if (!required) return nullable
  return isPlain(type) && fieldsOf(type).every((f) => declare(type, f).start) ? { type, start: `${type}()` } : { type }
}

function sharedFields(union) {
  const [first, ...others] = membersOf(union).map((name) => ({ name, fields: fieldsOf(name).filter((f) => !constant(f.schema)) }))
  return first.fields.flatMap((field) => {
    const same = others.map((o) => o.fields.find((f) => f.key === field.key))
    if (same.includes(undefined)) return []
    const types = [...new Set([field, ...same].map((f) => typeOf(f.schema)))]
    if (types.length === 1) return [{ ...field, type: declare(first.name, field).type }]
    const base = [types[0], ...basesOf(types[0])].find((b) => types.every((t) => t === b || basesOf(t).includes(b)))
    return base ? [{ ...field, type: `Any${base}`, base, schema: { $ref: base } }] : []
  })
}

const sharedBases = new Set(unions.flatMap((u) => sharedFields(u).flatMap((f) => f.base ?? [])))

function parentsOf(name) {
  const inside = isUnion(name) ? membersOf(name) : [name]
  const around = unions.filter((u) => u !== name && inside.every((m) => membersOf(u).includes(m)))
  const closest = around.filter((u) => !around.some((o) => o !== u && membersOf(o).every((m) => membersOf(u).includes(m))))
  return [...closest, ...[name, ...basesOf(name)].filter((b) => sharedBases.has(b)).map((b) => `Any${b}`)]
}

const inherited = (parents) =>
  new Set(parents.flatMap((p) => (isUnion(p) ? sharedFields(p) : fieldsOf(p.slice("Any".length)))).map((f) => f.key))
const extending = (parents) => (parents.length ? ` : ${parents.join(", ")}` : "")
const entityType = (value) => `EntityType.${upper(value)}`

function enumClass(name) {
  const entries = schemas[name].enum.map((v) => `    @SerialName("${v}") ${upper(v)}("${v}"),`)
  return ["@Serializable", `enum class ${name}(override val value: String) : Coded {`, ...entries, "}"]
}

function dataClass(name, { owner = name, fields = fieldsOf(name), parents = parentsOf(name) } = {}) {
  const kind = fields.find((f) => constant(f.schema))
  const above = inherited(parents)
  const lines = fields
    .filter((f) => f !== kind)
    .map((f) => ({ ...f, ...declare(owner, f) }))
    .sort((a, b) => Boolean(a.start) - Boolean(b.start))
    .flatMap(({ key, schema, type, start }) => [
      ...doc(schema.description, "    "),
      `    ${serialName(key)}${above.has(key) ? "override " : ""}val ${variable(key)}: ${type}${start ? ` = ${start}` : ""},`,
    ])
  const head = [...doc(schemas[name]?.description), "@Serializable"]
  if (!lines.length) return [...head, `class ${name}${extending(parents)}`]
  const typed = kind && [" {", `    @EncodeDefault override val type: EntityType = ${entityType(constant(kind.schema))}`, "}"]
  const [open = "", ...rest] = typed ?? []
  return [...head, `data class ${name}(`, ...lines, `)${extending(parents)}${open}`, ...rest]
}

function baseInterface(name) {
  const lines = fieldsOf(name).flatMap((f) => [
    ...doc(f.schema.description, "    "),
    `    val ${variable(f.key)}: ${declare(name, f).type}`,
  ])
  return [`interface Any${name} {`, ...lines, "}"]
}

function unionInterface(name) {
  const parents = parentsOf(name)
  const above = inherited(parents)
  const fields = sharedFields(name)
  const lines = fields.flatMap((f) => [
    ...doc(f.schema.description, "    "),
    `    ${above.has(f.key) ? "override " : ""}val ${variable(f.key)}: ${f.type}`,
  ])
  const newer = answered.has(name) && `Unknown${name}`
  return separated([
    [
      `@Serializable(with = ${name}Serializer::class)`,
      `sealed interface ${name}${extending(parents.length ? parents : ["Typed"])} {`,
      ...lines,
      "}",
    ],
    newer
      ? [
          ...doc("An item of a type this app doesn't know, from a newer server."),
          ...dataClass(newer, { owner: name, fields, parents: [name] }).slice(0, -1),
          `) : ${name} {`,
          "    override val type: EntityType?",
          "        get() = null",
          "}",
        ]
      : [],
    [
      `object ${name}Serializer :`,
      `    UnionSerializer<${name}>(`,
      `        "${name}",`,
      "        mapOf(",
      ...membersOf(name).map((m) => `            ${entityType(discriminatorOf(m))} to ${m}.serializer(),`),
      "        ),",
      ...(newer ? [`        ${newer}.serializer(),`] : []),
      "    )",
    ],
  ])
}

const discriminatorOf = (member) => constant(fieldsOf(member).find((f) => constant(f.schema)).schema)

function changeClass(name) {
  const lines = fieldsOf(name).flatMap((f) => {
    const type = typeOf(f.schema)
    return [...doc(f.schema.description, "    "), `    var ${variable(f.key)}: ${type}? by field("${f.key}", ${type}.serializer())`]
  })
  return [
    `class ${name} : Change() {`,
    ...lines,
    "}",
    "",
    ...doc("The properties set here change; null clears one."),
    `fun ${name[0].toLowerCase()}${name.slice(1)}(edit: ${name}.() -> Unit): JsonObject = ${name}().apply(edit).toJson()`,
  ]
}

function schemaCode(name) {
  if (isEnum(name)) return enumClass(name)
  if (isUnion(name)) return unionInterface(name)
  if (changes.has(name)) return changeClass(name)
  if (sharedBases.has(name)) return [...baseInterface(name), "", ...dataClass(name)]
  return named.has(name) ? dataClass(name) : []
}

function operationCode(op) {
  const success = Object.entries(op.responses).find(([status]) => status.startsWith("2"))[1]
  const [asks, answers] = [op.requestBody?.content ?? {}, success.content ?? {}]
  const isJson = [asks, answers].every((content) => Object.keys(content).every((kind) => kind === "application/json"))
  const params = (op.parameters ?? []).filter((p) => p.in !== "header")
  const isSwitch = (p) => constant(p.schema) === "1"
  const declared = [
    ...params.filter((p) => p.required).map((p) => `${variable(p.name)}: ${typeOf(p.schema)}`),
    ...(isJson && op.requestBody ? [`body: ${typeOf(asks["application/json"].schema)}`] : []),
    ...params
      .filter((p) => !p.required)
      .map((p) => `${variable(p.name)}: ${isSwitch(p) ? "Boolean = false" : `${typeOf(p.schema)}? = null`}`),
  ]
  const signature = `fun ${op.operationId}(${declared.join(", ")})`
  const path = op.path.replace(/\{(\w+)\}/g, (_match, name) => `\${segment(${variable(name)})}`)
  const query = params
    .filter((p) => p.in === "query")
    .map((p) => `"${p.name}" to ${variable(p.name)}${isSwitch(p) ? '.let { if (it) "1" else null }' : ""}`)
  const address = `address(${[`"${path}"`, ...query].join(", ")})`
  const about = doc([op.summary, op.description].filter(Boolean).join(". "), "    ")
  if (!isJson) {
    const parts = Object.keys(asks["multipart/form-data"]?.schema.properties ?? {})
    return {
      path: [...about, `    ${signature}: String = ${address}`],
      form: parts.length
        ? [`    object ${upper(op.operationId)} {`, ...parts.map((p) => `        const val ${upper(p)} = "${p}"`), "    }"]
        : [],
    }
  }
  const send = `send("${op.method}", ${address}${op.requestBody ? ", wire.encodeToString(body)" : ""})`
  const answer = answers["application/json"] && typeOf(answers["application/json"].schema)
  return {
    call: answer
      ? [...about, `    suspend ${signature}: ${answer} = wire.decodeFromString(${send})`]
      : [...about, `    suspend ${signature} {`, `        ${send}`, "    }"],
  }
}

const calls = operations.map(operationCode)
const typesOf = unions
  .filter((u) => answered.has(u))
  .flatMap((u) => [[u, membersOf(u)], ...membersOf(u).map((m) => [m, [m]])])
  .map(([name, members]) => `        ${name}::class to listOf(${members.map((m) => entityType(discriminatorOf(m))).join(", ")}),`)

const imports = [
  "kotlin.reflect.KClass",
  "kotlinx.serialization.EncodeDefault",
  "kotlinx.serialization.ExperimentalSerializationApi",
  "kotlinx.serialization.SerialName",
  "kotlinx.serialization.Serializable",
  "kotlinx.serialization.builtins.serializer",
  "kotlinx.serialization.json.JsonElement",
  "kotlinx.serialization.json.JsonObject",
]

const code = [
  "// Code generated by scripts/gen-kotlin.mjs from the server's OpenAPI description. DO NOT EDIT.",
  "",
  "@file:OptIn(ExperimentalSerializationApi::class)",
  "",
  "package app.arza.data",
  "",
  ...imports.map((name) => `import ${name}`),
  "",
  ...separated([
    ...Object.keys(schemas).map(schemaCode),
    ["val entityTypes: Map<KClass<out Entity>, List<EntityType>> =", "    mapOf(", ...new Set(typesOf), "    )"],
    [
      ...doc("Every call the server answers with JSON."),
      "abstract class Endpoints {",
      "    protected abstract suspend fun send(method: String, address: String, body: String? = null): String",
      "",
      ...separated(calls.map((c) => c.call ?? [])),
      "}",
    ],
    [...doc("Where files, covers, uploads and the live events are."), "object Paths {", ...separated(calls.map((c) => c.path ?? [])), "}"],
    [...doc("The names of the parts of a form."), "object Forms {", ...separated(calls.map((c) => c.form ?? [])), "}"],
  ]),
  "",
].join("\n")

if (!process.argv.includes("--check")) writeFileSync(inRepo(target), code)
else if (readFileSync(inRepo(target), "utf8") !== code) {
  console.error(`${target} doesn't match ${source}.`)
  process.exitCode = 1
}
