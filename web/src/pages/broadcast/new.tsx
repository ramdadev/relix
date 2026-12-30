import {
  ChevronLeftIcon,
  ChevronRightIcon,
  CircleAlertIcon,
  FileIcon,
  MegaphoneIcon,
} from "lucide-react"
import { useEffect, useId, useMemo, useRef, useState } from "react"
import { useNavigate } from "react-router"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { FileField } from "@/components/file-field"
import { Page } from "@/components/page"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Bubble, BubbleContent } from "@/components/ui/bubble"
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
  FieldTitle,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { t } from "@/i18n"
import {
  checkTags,
  fillIn,
  MAX_RECIPIENTS,
  roughDuration,
} from "@/lib/broadcasts"
import { devicePath, useDeviceId } from "@/lib/current-device"
import { formatPhone, isGroupJid } from "@/lib/format"
import { keys, useAction, useDeviceApi } from "@/lib/queries"
import type { BroadcastPerson } from "@/lib/types"
import {
  AudiencePicker,
  NO_AUDIENCE,
  toAudience,
  type AudienceInput,
} from "@/pages/broadcast/audience"
import { CAREFUL_PACE, PaceFields, readPace } from "@/pages/broadcast/pace"

const MAX_FILE = 50 * 1024 * 1024
const NO_COLUMNS: string[] = []

export default function NewBroadcastPage() {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const navigate = useNavigate()
  const [input, setInput] = useState<AudienceInput>(NO_AUDIENCE)
  const [name, setName] = useState("")
  const [message, setMessage] = useState("")
  const [file, setFile] = useState<File>()
  const [pace, setPace] = useState(CAREFUL_PACE)

  const audience = useMemo(() => toAudience(input), [input])
  const { people } = audience
  const columns = (input.from === "sheet" && input.sheet?.columns) || NO_COLUMNS
  const text = message.trim()
  const { unknown, used } = checkTags(text, columns)
  const incomplete =
    used.length === 0
      ? 0
      : people.filter((person) =>
          used.some((column) => !person.values?.[column])
        ).length
  const { settings, errors, valid } = readPace(pace)
  const tooLarge = !!file && file.size > MAX_FILE
  const tooMany = people.length > MAX_RECIPIENTS
  const ready =
    people.length > 0 &&
    !tooMany &&
    (input.from === "sheet" || audience.invalid.length === 0) &&
    (text !== "" || !!file) &&
    unknown.length === 0 &&
    !tooLarge &&
    valid

  const start = useAction(
    () =>
      device.startBroadcast(
        {
          ...settings,
          name: name.trim(),
          message: text,
          // Only the values that the message needs are stored.
          recipients: people.map(({ phone, values }) => ({
            phone,
            ...(used.length > 0 && {
              values: Object.fromEntries(
                used.map((column) => [column, values?.[column] ?? ""])
              ),
            }),
          })),
        },
        file
      ),
    {
      success: t("Broadcast started"),
      invalidate: [keys.device(deviceId, "broadcasts")],
      onSuccess: (broadcast) =>
        navigate(devicePath(deviceId, `broadcast/${broadcast.id}`)),
    }
  )

  return (
    <Page
      title={t("New broadcast")}
      description={t(
        "It runs on the server, so you can close this page once it has started."
      )}
    >
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle>{t("Recipients")}</CardTitle>
              <CardDescription>
                {t(
                  "Only write to people who expect it. WhatsApp blocks numbers that get reported."
                )}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <AudiencePicker
                value={input}
                audience={audience}
                onChange={setInput}
              />
              {tooMany && (
                <FieldError className="mt-3">
                  {t("A broadcast can have at most {count} recipients.", {
                    count: MAX_RECIPIENTS,
                  })}
                </FieldError>
              )}
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle>{t("Message")}</CardTitle>
            </CardHeader>
            <CardContent>
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor={`${id}-name`}>
                    {t("Name (optional)")}
                  </FieldLabel>
                  <Input
                    id={`${id}-name`}
                    maxLength={100}
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                  />
                  <FieldDescription>
                    {t("Only for you, to find it again.")}
                  </FieldDescription>
                </Field>
                <MessageField
                  value={message}
                  columns={columns}
                  unknown={unknown}
                  onChange={setMessage}
                />
                <Field data-invalid={tooLarge || undefined}>
                  <FieldTitle>{t("File (optional)")}</FieldTitle>
                  <FileField
                    file={file}
                    invalid={tooLarge}
                    onChange={setFile}
                  />
                  {tooLarge ? (
                    <FieldError>
                      {t("The file can be at most 50 MB.")}
                    </FieldError>
                  ) : (
                    <FieldDescription>
                      {t(
                        "JPEG, PNG and MP4 files show in the chat, others arrive as a document. The message becomes the caption."
                      )}
                    </FieldDescription>
                  )}
                </Field>
              </FieldGroup>
            </CardContent>
          </Card>
        </div>
        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle>{t("Preview")}</CardTitle>
              <CardDescription>
                {t("What each person receives.")}
              </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
              <MessagePreview people={people} message={text} file={file} />
              {incomplete > 0 && (
                <Alert>
                  <CircleAlertIcon />
                  <AlertDescription>
                    {t(
                      "{count} people have an empty cell for a tag in the message, so that part stays blank.",
                      { count: incomplete }
                    )}
                  </AlertDescription>
                </Alert>
              )}
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle>{t("Pace")}</CardTitle>
              <CardDescription>
                {t(
                  "Slow and spread out lowers the risk of a ban, but doesn't remove it. Numbers without WhatsApp are skipped."
                )}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <PaceFields value={pace} errors={errors} onChange={setPace} />
            </CardContent>
          </Card>
          <ConfirmDialog
            trigger={
              <Button className="self-start" disabled={!ready}>
                <MegaphoneIcon data-icon="inline-start" />
                {t("Start broadcast")}
              </Button>
            }
            title={t("Send to {count} people?", { count: people.length })}
            description={estimate(people.length, settings)}
            action={t("Send")}
            onConfirm={() => start.mutateAsync()}
          />
        </div>
      </div>
    </Page>
  )
}

function estimate(
  count: number,
  { min_delay, max_delay, daily_limit }: ReturnType<typeof readPace>["settings"]
) {
  if (daily_limit > 0 && count > daily_limit) {
    return t(
      "With the daily limit, this takes at least {count} days. You can pause or cancel it at any time.",
      { count: Math.ceil(count / daily_limit) }
    )
  }
  return t(
    "This takes about {duration} of sending time. You can pause or cancel it at any time.",
    { duration: roughDuration((count - 1) * ((min_delay + max_delay) / 2)) }
  )
}

function MessageField({
  value,
  columns,
  unknown,
  onChange,
}: {
  value: string
  columns: string[]
  unknown: string[]
  onChange: (message: string) => void
}) {
  const id = useId()
  const input = useRef<HTMLTextAreaElement>(null)
  const cursor = useRef<number>(undefined)

  // Puts the cursor behind a tag that was just added.
  useEffect(() => {
    if (cursor.current === undefined) return
    input.current?.focus()
    input.current?.setSelectionRange(cursor.current, cursor.current)
    cursor.current = undefined
  }, [value])

  function insert(column: string) {
    const tag = `{${column}}`
    const start = input.current?.selectionStart ?? value.length
    const end = input.current?.selectionEnd ?? value.length
    cursor.current = start + tag.length
    onChange(value.slice(0, start) + tag + value.slice(end))
  }

  return (
    <Field data-invalid={unknown.length > 0 || undefined}>
      <FieldLabel htmlFor={id}>{t("Message")}</FieldLabel>
      <Textarea
        ref={input}
        id={id}
        rows={6}
        className="max-h-80"
        aria-invalid={unknown.length > 0 || undefined}
        value={value}
        onChange={(event) => onChange(event.target.value)}
      />
      {columns.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {columns.map((column) => (
            <Button
              key={column}
              type="button"
              variant="secondary"
              size="xs"
              className="max-w-full"
              onClick={() => insert(column)}
            >
              <span className="truncate">{`{${column}}`}</span>
            </Button>
          ))}
        </div>
      )}
      {unknown.length > 0 ? (
        <FieldError>
          {t("There is no column for {tags}.", {
            tags: unknown.map((tag) => `{${tag}}`).join(", "),
          })}
        </FieldError>
      ) : (
        <FieldDescription>
          {columns.length > 0
            ? t("Click a tag to put that person's value at the cursor.")
            : t(
                "To write something personal, such as a name, take the recipients from a CSV file."
              )}
        </FieldDescription>
      )}
    </Field>
  )
}

function MessagePreview({
  people,
  message,
  file,
}: {
  people: BroadcastPerson[]
  message: string
  file?: File
}) {
  const [chosen, setChosen] = useState(0)
  const index = Math.min(chosen, Math.max(people.length - 1, 0))
  const person = people.at(index)

  return (
    <div className="flex flex-col gap-3">
      {person && (
        <div className="flex items-center justify-between gap-2">
          <span className="truncate text-sm font-medium tabular-nums">
            {isGroupJid(person.phone) ? t("Group") : formatPhone(person.phone)}
          </span>
          <div className="flex shrink-0 items-center gap-1">
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={t("Previous person")}
              disabled={index === 0}
              onClick={() => setChosen(index - 1)}
            >
              <ChevronLeftIcon />
            </Button>
            <span className="text-xs text-muted-foreground tabular-nums">
              {t("{done} of {total}", {
                done: index + 1,
                total: people.length,
              })}
            </span>
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={t("Next person")}
              disabled={index >= people.length - 1}
              onClick={() => setChosen(index + 1)}
            >
              <ChevronRightIcon />
            </Button>
          </div>
        </div>
      )}
      {message || file ? (
        <Bubble align="end" tail>
          <BubbleContent className="wrap-anywhere whitespace-pre-wrap">
            {file && (
              <span className="flex items-center gap-1.5 font-medium">
                <FileIcon className="size-4 shrink-0" />
                {file.name}
              </span>
            )}
            {fillIn(message, person?.values)}
          </BubbleContent>
        </Bubble>
      ) : (
        <p className="text-sm text-muted-foreground">
          {t("Write a message to see it here.")}
        </p>
      )}
    </div>
  )
}
