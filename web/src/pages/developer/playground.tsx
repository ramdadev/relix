import { useMutation, useQueryClient } from "@tanstack/react-query"
import { RotateCcwIcon, SendIcon } from "lucide-react"
import { useId, useMemo, useRef, useState } from "react"

import { CodeBlock } from "@/components/code-block"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { CopyButton } from "@/components/copy-button"
import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"
import { t } from "@/i18n"
import { formData, tryRequest } from "@/lib/api"
import { CODE_SAMPLES, type FormValue } from "@/lib/code-samples"
import {
  buildPath,
  fillExample,
  type Endpoint,
  type Parameter,
} from "@/lib/openapi"
import type { Device } from "@/lib/types"
import { MethodBadge } from "@/pages/developer/method-badge"
import { ParamField, UploadField } from "@/pages/developer/param-field"
import { ResponseCard } from "@/pages/developer/response-card"

const HOUR = 60 * 60_000

function parseJson(text: string): { value?: unknown; error?: string } {
  if (!text.trim()) return {}
  try {
    return { value: JSON.parse(text) }
  } catch (error) {
    return { error: (error as Error).message }
  }
}

/** Edits, sends and shows one request. Render it with a key per endpoint. */
export function Playground({
  endpoint,
  device,
  apiKey,
  onApiKeyChange,
}: {
  endpoint: Endpoint
  device?: Device
  apiKey: string
  onApiKeyChange: (key: string) => void
}) {
  const id = useId()
  const client = useQueryClient()
  const result = useRef<HTMLDivElement>(null)
  const { method, parameters, jsonExample, formFields } = endpoint
  const forDevice = endpoint.path.startsWith("/api/devices/{id}")
  const phone = (forDevice && device?.phone) || ""

  // Only what the user typed is stored, so the rest follows the number switcher.
  const [params, setParams] = useState<Record<string, string>>({})
  const [typedBody, setTypedBody] = useState<string>()
  const [form, setForm] = useState<Record<string, FormValue | undefined>>({})
  const [upload, setUpload] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [soon] = useState(() => new Date(Date.now() + HOUR))

  const exampleBody = useMemo(
    () =>
      jsonExample === undefined
        ? ""
        : JSON.stringify(fillExample(jsonExample, phone, soon), null, 2),
    [jsonExample, phone, soon]
  )
  const body = typedBody ?? exampleBody
  const json = parseJson(body)

  const paramValue = ({ name, in: place }: Parameter) =>
    params[name] ??
    (forDevice && place === "path" && name === "id" ? (device?.id ?? "") : "")
  const formValue = (name: string) =>
    form[name] ?? (name === "phone" ? phone : undefined)

  const path = buildPath(endpoint, paramValue)
  const url = window.location.origin + path
  const formEntries = (formFields ?? []).flatMap(({ name }) => {
    const value = formValue(name)
    return value ? [[name, value] as [string, FormValue]] : []
  })

  const missing = parameters.some(
    (parameter) => parameter.required && !paramValue(parameter).trim()
  )
  const invalidBody = !upload && !!json.error

  const send = useMutation({
    mutationFn: () =>
      tryRequest({
        method,
        path,
        apiKey: apiKey.trim(),
        body: upload ? formData(Object.fromEntries(formEntries)) : json.value,
      }),
    onSuccess: () => {
      // The request may have changed anything the other pages show.
      if (method !== "GET") client.invalidateQueries()
    },
    onSettled: () => {
      // On phones the response is below the form, out of sight.
      const top = result.current?.getBoundingClientRect().top ?? 0
      if (top > window.innerHeight - 150) {
        result.current?.scrollIntoView({ behavior: "smooth", block: "start" })
      }
    },
  })

  const jsonField = (
    <Field data-invalid={invalidBody || undefined}>
      <div className="flex min-h-7 items-center justify-between gap-2">
        <FieldLabel htmlFor={`${id}-body`}>{t("JSON body")}</FieldLabel>
        {typedBody !== undefined && (
          <Button
            type="button"
            variant="ghost"
            size="xs"
            onClick={() => setTypedBody(undefined)}
          >
            <RotateCcwIcon data-icon="inline-start" />
            {t("Reset")}
          </Button>
        )}
      </div>
      <Textarea
        id={`${id}-body`}
        className="max-h-112 font-mono text-xs leading-relaxed md:text-xs"
        spellCheck={false}
        autoCapitalize="off"
        autoComplete="off"
        value={body}
        aria-invalid={invalidBody || undefined}
        onChange={(event) => setTypedBody(event.target.value)}
      />
      {invalidBody ? (
        <FieldError>{json.error}</FieldError>
      ) : (
        phone &&
        exampleBody.includes(phone) && (
          <FieldDescription>
            {t(
              "Filled with your own number, so a test doesn't reach someone else."
            )}
          </FieldDescription>
        )
      )}
    </Field>
  )

  const sample = {
    method,
    url,
    json: upload ? undefined : json.value,
    form: upload ? formEntries : undefined,
  }

  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (method === "DELETE") setConfirming(true)
        else send.mutate()
      }}
    >
      <div className="flex flex-col gap-2 sm:flex-row">
        <InputGroup className="h-10 bg-card">
          <InputGroupAddon>
            <MethodBadge endpoint={endpoint} />
          </InputGroupAddon>
          <InputGroupInput
            aria-label={t("Request URL")}
            className="font-mono text-xs md:text-xs"
            value={url}
            readOnly
          />
          <InputGroupAddon align="inline-end">
            <CopyButton value={url} label={t("Copy URL")} />
          </InputGroupAddon>
        </InputGroup>
        <SubmitButton
          className="h-10 px-5"
          variant={method === "DELETE" ? "destructive" : "default"}
          icon={SendIcon}
          pending={send.isPending}
          disabled={missing || invalidBody}
        >
          {t("Send request")}
        </SubmitButton>
      </div>

      <div className="grid grid-cols-1 items-start gap-4 @3xl:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("Request")}</CardTitle>
            <CardDescription>
              {t("Runs on this server for real, not in a sandbox.")}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <FieldGroup>
              {parameters.map((parameter) => (
                <ParamField
                  key={parameter.name}
                  parameter={parameter}
                  value={paramValue(parameter)}
                  onChange={(value) =>
                    setParams((current) => ({
                      ...current,
                      [parameter.name]: value,
                    }))
                  }
                />
              ))}
              {formFields ? (
                <Tabs
                  value={upload ? "upload" : "json"}
                  onValueChange={(next) => setUpload(next === "upload")}
                >
                  <TabsList>
                    <TabsTrigger value="json">JSON</TabsTrigger>
                    <TabsTrigger value="upload">{t("File upload")}</TabsTrigger>
                  </TabsList>
                  <TabsContent value="json" className="pt-2">
                    {jsonField}
                  </TabsContent>
                  <TabsContent value="upload" className="pt-2">
                    <FieldGroup>
                      {formFields.map((field) => (
                        <UploadField
                          key={field.name}
                          field={field}
                          value={formValue(field.name)}
                          onChange={(value) =>
                            setForm((current) => ({
                              ...current,
                              [field.name]: value,
                            }))
                          }
                        />
                      ))}
                    </FieldGroup>
                  </TabsContent>
                </Tabs>
              ) : (
                jsonExample !== undefined && jsonField
              )}
              <Field>
                <FieldLabel htmlFor={`${id}-key`}>
                  {t("API key (optional)")}
                </FieldLabel>
                <Input
                  id={`${id}-key`}
                  type="password"
                  autoComplete="new-password"
                  value={apiKey}
                  onChange={(event) => onApiKeyChange(event.target.value)}
                />
                <FieldDescription>
                  {t(
                    "Tests what a key can do. Without one, your dashboard sign-in is used."
                  )}
                </FieldDescription>
              </Field>
            </FieldGroup>
          </CardContent>
        </Card>

        <div ref={result} className="flex min-w-0 scroll-mt-4 flex-col gap-4">
          <ResponseCard
            response={send.data}
            error={send.error}
            pending={send.isPending}
            example={endpoint.responseExample}
          />
          <Card>
            <CardHeader>
              <CardTitle>{t("Code")}</CardTitle>
              <CardDescription>
                {t("The same request, ready for your own app.")}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <Tabs defaultValue="curl">
                <TabsList>
                  {CODE_SAMPLES.map(({ value, label }) => (
                    <TabsTrigger key={value} value={value}>
                      {label}
                    </TabsTrigger>
                  ))}
                </TabsList>
                {CODE_SAMPLES.map(({ value, build }) => (
                  <TabsContent key={value} value={value}>
                    <CodeBlock label="code" code={build(sample)} />
                  </TabsContent>
                ))}
              </Tabs>
            </CardContent>
          </Card>
        </div>
      </div>

      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={t("Send this DELETE request?")}
        description={t("{action}. This can't be undone.", {
          action: endpoint.summary,
        })}
        action={t("Send request")}
        // The response card shows a failure, so the dialog can close either way.
        onConfirm={() => send.mutateAsync().catch(() => undefined)}
      />
    </form>
  )
}
