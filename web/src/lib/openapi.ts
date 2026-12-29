export type Method = "GET" | "POST" | "PUT" | "DELETE"

type Schema = {
  type?: string
  format?: string
  enum?: string[]
  description?: string
  properties?: Record<string, Schema>
}

type MediaType = { schema?: Schema; example?: unknown }

export type Parameter = {
  name: string
  in: "path" | "query"
  required?: boolean
  description?: string
  example?: unknown
  schema?: Schema
}

type Operation = {
  tags: string[]
  summary: string
  description?: string
  parameters?: Parameter[]
  requestBody?: { content: Record<string, MediaType> }
  responses: Record<string, { content?: Record<string, MediaType> }>
}

/** The parts of /openapi.json the playground uses. */
export type OpenApiSpec = {
  tags: { name: string; description: string }[]
  paths: Record<string, Partial<Record<Lowercase<Method>, Operation>>>
}

export type FormFieldSpec = Schema & { name: string }

export type Endpoint = {
  /** Method and path, which is also how the URL points to it. */
  id: string
  method: Method
  path: string
  tag: string
  summary: string
  description?: string
  parameters: Parameter[]
  /** The example JSON body; undefined when the endpoint takes none. */
  jsonExample?: unknown
  /** Fields of the file upload form, for endpoints that accept one. */
  formFields?: FormFieldSpec[]
  responseExample?: unknown
  isWebSocket: boolean
}

export type EndpointGroup = { name: string; endpoints: Endpoint[] }

// Swagger UI is a page to read, not a request to try.
const HIDDEN_PATHS = ["/docs"]

function toEndpoint(method: Method, path: string, op: Operation): Endpoint {
  const body = op.requestBody?.content
  const form = body?.["multipart/form-data"]?.schema?.properties
  const success = Object.entries(op.responses).find(([status]) =>
    status.startsWith("2")
  )?.[1]

  return {
    id: `${method} ${path}`,
    method,
    path,
    tag: op.tags[0],
    summary: op.summary,
    description: op.description,
    parameters: op.parameters ?? [],
    jsonExample: body?.["application/json"]?.example,
    formFields:
      form &&
      Object.entries(form).map(([name, schema]) => ({ name, ...schema })),
    responseExample: success?.content?.["application/json"]?.example,
    isWebSocket: path === "/ws",
  }
}

/** Endpoints in the order the spec lists its tags. */
export function groupEndpoints(spec: OpenApiSpec): EndpointGroup[] {
  const endpoints = Object.entries(spec.paths)
    .filter(([path]) => !HIDDEN_PATHS.includes(path))
    .flatMap(([path, operations]) =>
      Object.entries(operations).map(([method, operation]) =>
        toEndpoint(method.toUpperCase() as Method, path, operation)
      )
    )
  return spec.tags
    .map(({ name }) => ({
      name,
      endpoints: endpoints.filter((endpoint) => endpoint.tag === name),
    }))
    .filter((group) => group.endpoints.length > 0)
}

export function searchEndpoints(groups: EndpointGroup[], term: string) {
  const words = term.toLowerCase().split(/\s+/).filter(Boolean)
  return groups
    .map((group) => ({
      ...group,
      endpoints: group.endpoints.filter(({ id, summary }) => {
        const text = `${group.name} ${id} ${summary}`.toLowerCase()
        return words.every((word) => text.includes(word))
      }),
    }))
    .filter((group) => group.endpoints.length > 0)
}

const PHONE_IN_EXAMPLE = /\b62\d{8,13}\b/g
const ISO_TIME = /^\d{4}-\d{2}-\d{2}T[\d:.]+Z$/

/**
 * Makes an example safe and ready to send. Its phone numbers may belong to
 * someone, so they become the user's own, and its past times move ahead.
 */
export function fillExample(
  value: unknown,
  phone: string,
  time: Date
): unknown {
  if (typeof value === "string") {
    if (ISO_TIME.test(value)) return time.toISOString()
    return value.replace(PHONE_IN_EXAMPLE, phone)
  }
  if (Array.isArray(value)) {
    const items = value.map((item) => fillExample(item, phone, time))
    return items.filter(
      (item, index) => typeof item !== "string" || items.indexOf(item) === index
    )
  }
  if (value && typeof value === "object") {
    return Object.fromEntries(
      Object.entries(value).map(([key, item]) => [
        key,
        fillExample(item, phone, time),
      ])
    )
  }
  return value
}

/** Fills in the path and query. A missing path value keeps its {placeholder}. */
export function buildPath(
  { path, parameters }: Endpoint,
  valueOf: (parameter: Parameter) => string
) {
  let result = path
  const query = new URLSearchParams()
  for (const parameter of parameters) {
    const value = valueOf(parameter)
    if (!value) continue
    if (parameter.in === "path") {
      result = result.replace(`{${parameter.name}}`, () =>
        encodeURIComponent(value)
      )
    } else {
      query.set(parameter.name, value)
    }
  }
  return query.size > 0 ? `${result}?${query}` : result
}
