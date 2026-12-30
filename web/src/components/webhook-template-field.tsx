import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { useDeferredValue, useEffect, useId, useRef, useState } from "react"

import { CodeBlock } from "@/components/code-block"
import { Button } from "@/components/ui/button"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  FieldTitle,
} from "@/components/ui/field"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Textarea } from "@/components/ui/textarea"
import { t } from "@/i18n"
import { api } from "@/lib/api"
import type { WebhookEvent } from "@/lib/types"

/** What the fields of a template are called here. A field without a name shows as it is. */
const TAGS: Record<string, string> = {
  Event: t("Event"),
  MessageID: t("Message ID"),
  MessageIDs: t("Message IDs"),
  DeviceID: t("Your number"),
  From: t("Sender's number"),
  Chat: t("Chat"),
  Sender: t("Sender's WhatsApp ID"),
  PushName: t("Sender's name"),
  FromMe: t("Sent by you"),
  Message: t("Message text"),
  MediaType: t("File type"),
  MediaMime: t("File format"),
  Caption: t("Caption"),
  QuotedID: t("Replied message ID"),
  IsGroup: t("In a group"),
  Available: t("Is online"),
  Reaction: t("Reaction"),
  Options: t("Chosen options"),
  Status: t("Status"),
  Action: t("What changed"),
  Value: t("New value"),
  Participants: t("Members"),
  CallID: t("Call ID"),
  Video: t("Video call"),
  Reason: t("Reason"),
  Time: t("Time"),
}

const EXAMPLE = `{
  "event": {{json .Event}},
  "from": {{json .From}},
  "name": {{json .PushName}},
  "text": {{json .Message}},
  "time": {{json .Time}}
}`

function isJson(text: string) {
  try {
    JSON.parse(text)
    return true
  } catch {
    return false
  }
}

/** Adds a field to a JSON object, named as in the standard JSON. */
function addField(template: string, field: string) {
  const name = field.replace(/([a-z])([A-Z])/g, "$1_$2").toLowerCase()
  const line = `  "${name}": {{json .${field}}}`
  const text = template.trim()
  if (text === "") return `{\n${line}\n}`
  // Not an object, or an empty one.
  if (!/^\{[^]*\S\s*\}$/.test(text)) return undefined
  return `${text.slice(0, -1).trimEnd()},\n${line}\n}`
}

/** The format of webhook requests, with tags to click and a preview. */
export function WebhookTemplateField({
  events,
  value,
  onChange,
}: {
  /** The events that are sent, to preview one of them. */
  events: { value: WebhookEvent; label: string }[]
  value: string
  onChange: (template: string) => void
}) {
  const id = useId()
  const input = useRef<HTMLTextAreaElement>(null)
  const cursor = useRef<number>(undefined)
  // Until someone clicks or types in the text, tags add whole lines to it.
  const [edited, setEdited] = useState(false)
  const [chosen, setChosen] = useState<WebhookEvent>()
  // The event may have been switched off since.
  const event = events.find((item) => item.value === chosen) ?? events[0]
  const template = useSettled(value)
  const preview = useQuery({
    queryKey: ["webhook-preview", event.value, template],
    queryFn: () => api.previewWebhook(template, event.value),
    placeholderData: keepPreviousData,
    retry: false,
  })
  // The tags stay while a template is unfinished.
  const example = useQuery({
    queryKey: ["webhook-preview", event.value, ""],
    queryFn: () => api.previewWebhook("", event.value),
    placeholderData: keepPreviousData,
  })
  const body = useDeferredValue(preview.data?.body ?? "")

  // Puts the cursor behind a tag that was just added.
  useEffect(() => {
    if (cursor.current === undefined) return
    input.current?.focus()
    input.current?.setSelectionRange(cursor.current, cursor.current)
    cursor.current = undefined
  }, [value])

  function insert(field: string) {
    const tag = `{{json .${field}}}`
    const next = edited ? undefined : addField(value, field)
    if (next) return onChange(next)
    const start = input.current?.selectionStart ?? value.length
    const end = input.current?.selectionEnd ?? value.length
    cursor.current = start + tag.length
    onChange(value.slice(0, start) + tag + value.slice(end))
  }

  return (
    <div className="flex flex-col gap-5">
      <Field data-invalid={preview.isError || undefined}>
        <div className="flex items-center justify-between gap-2">
          <FieldLabel htmlFor={`${id}-template`}>{t("Template")}</FieldLabel>
          {value.trim() === "" ? (
            <Button
              type="button"
              variant="outline"
              size="xs"
              onClick={() => {
                setEdited(false)
                onChange(EXAMPLE)
              }}
            >
              {t("Start with an example")}
            </Button>
          ) : (
            <Button
              type="button"
              variant="ghost"
              size="xs"
              onClick={() => {
                setEdited(false)
                onChange("")
              }}
            >
              {t("Clear")}
            </Button>
          )}
        </div>
        <Textarea
          ref={input}
          id={`${id}-template`}
          rows={6}
          className="max-h-96 min-h-36 font-mono"
          spellCheck={false}
          aria-invalid={preview.isError || undefined}
          value={value}
          onPointerDown={() => setEdited(true)}
          onKeyDown={() => setEdited(true)}
          onChange={(change) => onChange(change.target.value)}
        />
        {preview.isError && <FieldError>{preview.error.message}</FieldError>}
        <FieldDescription>
          {t(
            "Click tags to build the request, or write it yourself and click a tag to put that value at the cursor. Tags add the quotes themselves. Leave empty for the standard JSON."
          )}
        </FieldDescription>
      </Field>
      <Field>
        <FieldTitle>{t("Tags")}</FieldTitle>
        <div className="flex flex-wrap gap-1.5">
          {example.data?.fields.map((field) => (
            <Button
              key={field}
              type="button"
              variant="secondary"
              size="xs"
              title={`{{json .${field}}}`}
              onClick={() => insert(field)}
            >
              {TAGS[field] ?? field}
            </Button>
          ))}
        </div>
      </Field>
      <Field>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <FieldLabel htmlFor={`${id}-event`}>{t("Preview")}</FieldLabel>
          <Select
            items={events}
            value={event.value}
            onValueChange={(next) => next && setChosen(next)}
          >
            <SelectTrigger id={`${id}-event`} size="sm" className="w-48">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {events.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>
        {!preview.isError && preview.data && (
          <CodeBlock code={body} json label={t("preview")} />
        )}
        <FieldDescription>
          {!preview.isError && body !== "" && !isJson(body)
            ? t("This isn't valid JSON, so most apps can't read it.")
            : t("With example data. The tags change with the event.")}
        </FieldDescription>
      </Field>
    </div>
  )
}

/** The value once it hasn't changed for a moment, so typing doesn't ask the server each time. */
function useSettled(value: string) {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), 300)
    return () => clearTimeout(timer)
  }, [value])
  return settled
}
