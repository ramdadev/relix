import type { Method } from "@/lib/openapi"

export type FormValue = string | File

export type SampleRequest = {
  method: Method
  url: string
  json?: unknown
  form?: [name: string, value: FormValue][]
}

const KEY = "YOUR_API_KEY"

const shellQuote = (text: string) => `'${text.replaceAll("'", `'\\''`)}'`

const indent = (text: string, spaces: number) =>
  text.replaceAll("\n", `\n${" ".repeat(spaces)}`)

const pretty = (value: unknown) => JSON.stringify(value, null, 2)

function curl({ method, url, json, form }: SampleRequest) {
  const lines = [
    `curl -X ${method} ${shellQuote(url)}`,
    `-H 'X-API-Key: ${KEY}'`,
  ]
  if (json !== undefined) {
    lines.push("-H 'Content-Type: application/json'")
    lines.push(`-d ${shellQuote(pretty(json))}`)
  }
  for (const [name, value] of form ?? []) {
    lines.push(
      value instanceof File
        ? `-F ${shellQuote(`${name}=@${value.name}`)}`
        : `--form-string ${shellQuote(`${name}=${value}`)}`
    )
  }
  return lines.join(" \\\n  ")
}

function javascript({ method, url, json, form }: SampleRequest) {
  const lines: string[] = []
  if (form) {
    lines.push("const form = new FormData()")
    for (const [name, value] of form) {
      lines.push(
        value instanceof File
          ? `form.append(${JSON.stringify(name)}, file) // ${value.name}`
          : `form.append(${JSON.stringify(name)}, ${JSON.stringify(value)})`
      )
    }
    lines.push("")
  }
  lines.push(`const response = await fetch(${JSON.stringify(url)}, {`)
  lines.push(`  method: "${method}",`)
  if (json === undefined) {
    lines.push(`  headers: { "X-API-Key": "${KEY}" },`)
  } else {
    lines.push("  headers: {")
    lines.push(`    "X-API-Key": "${KEY}",`)
    lines.push('    "Content-Type": "application/json",')
    lines.push("  },")
    lines.push(`  body: JSON.stringify(${indent(pretty(json), 2)}),`)
  }
  if (form) lines.push("  body: form,")
  lines.push("})", "console.log(response.status, await response.text())")
  return lines.join("\n")
}

function pythonLiteral(value: unknown, depth = 0): string {
  const pad = "    ".repeat(depth + 1)
  const end = `\n${"    ".repeat(depth)}`
  if (value === null) return "None"
  if (typeof value === "boolean") return value ? "True" : "False"
  if (Array.isArray(value)) {
    if (value.length === 0) return "[]"
    const items = value.map((item) => pad + pythonLiteral(item, depth + 1))
    return `[\n${items.join(",\n")},${end}]`
  }
  if (typeof value === "object") {
    const entries = Object.entries(value as object)
    if (entries.length === 0) return "{}"
    const items = entries.map(
      ([key, item]) =>
        `${pad}${JSON.stringify(key)}: ${pythonLiteral(item, depth + 1)}`
    )
    return `{\n${items.join(",\n")},${end}}`
  }
  return JSON.stringify(value)
}

function python({ method, url, json, form }: SampleRequest) {
  const lines = [
    "import requests",
    "",
    "response = requests.request(",
    `    "${method}",`,
    `    ${JSON.stringify(url)},`,
    `    headers={"X-API-Key": "${KEY}"},`,
  ]
  if (json !== undefined) lines.push(`    json=${pythonLiteral(json, 1)},`)
  if (form) {
    const text = form.filter(([, value]) => !(value instanceof File))
    lines.push(`    data=${pythonLiteral(Object.fromEntries(text), 1)},`)
    for (const [name, value] of form) {
      if (value instanceof File) {
        lines.push(
          `    files={${JSON.stringify(name)}: open(${JSON.stringify(value.name)}, "rb")},`
        )
      }
    }
  }
  lines.push(")", "print(response.status_code, response.text)")
  return lines.join("\n")
}

export const CODE_SAMPLES = [
  { value: "curl", label: "cURL", build: curl },
  { value: "javascript", label: "JavaScript", build: javascript },
  { value: "python", label: "Python", build: python },
]

export const webSocketSample = (url: string) => `const key = "${KEY}"
const encodedKey = btoa(key)
  .replaceAll("+", "-")
  .replaceAll("/", "_")
  .replaceAll("=", "")

const socket = new WebSocket(${JSON.stringify(url)}, [
  "relix",
  \`key.\${encodedKey}\`,
])
socket.onmessage = (event) => console.log(JSON.parse(event.data))`
