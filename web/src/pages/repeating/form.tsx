import { useQuery } from "@tanstack/react-query"
import { useId, useState } from "react"

import {
  DatePicker,
  NumberSelect,
  TimeFields,
} from "@/components/date-time-field"
import { RecipientField } from "@/components/recipient-field"
import { SubmitButton } from "@/components/submit-button"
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
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { t } from "@/i18n"
import { useDeviceId } from "@/lib/current-device"
import {
  formatDateTime,
  normalizeRecipient,
  recipientError,
} from "@/lib/format"
import { keys, useAction, useDeviceApi } from "@/lib/queries"
import type { Repeating, RepeatRule } from "@/lib/types"
import { browserZone, LONG_DAYS, SHORT_DAYS, WEEKDAYS } from "./rule"

const DAYS_OF_MONTH = Array.from({ length: 31 }, (_, index) => ({
  value: index + 1,
  label: String(index + 1),
}))

const REPEAT = [
  { value: "daily", label: t("Every day") },
  { value: "weekly", label: t("On weekdays you pick") },
  { value: "monthly", label: t("Every month") },
] as const

const END = [
  { value: "never", label: t("Never") },
  { value: "date", label: t("On a date") },
  { value: "count", label: t("After a number of messages") },
] as const

type End = (typeof END)[number]["value"]

const toDay = (date: Date) =>
  [date.getFullYear(), date.getMonth() + 1, date.getDate()]
    .map((part) => String(part).padStart(2, "0"))
    .join("-")

function fromDay(day: string) {
  const [year, month, date] = day.split("-").map(Number)
  return new Date(year, month - 1, date)
}

function inAMonth() {
  const date = new Date()
  date.setMonth(date.getMonth() + 1)
  return date
}

function Choice<T extends string>({
  label,
  options,
  value,
  onChange,
}: {
  label: string
  options: readonly { value: T; label: string }[]
  value: T
  onChange: (value: T) => void
}) {
  const id = useId()
  return (
    <Field>
      <FieldTitle id={id}>{label}</FieldTitle>
      <ToggleGroup
        aria-labelledby={id}
        variant="outline"
        className="flex-wrap"
        value={[value]}
        onValueChange={([next]) => next && onChange(next as T)}
      >
        {options.map((option) => (
          <ToggleGroupItem
            key={option.value}
            value={option.value}
            className="aria-pressed:bg-primary aria-pressed:text-primary-foreground"
          >
            {option.label}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
    </Field>
  )
}

export function RepeatingForm({
  saved,
  onDone,
}: {
  /** Leave out to create one. */
  saved?: Repeating
  onDone: () => void
}) {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [to, setTo] = useState(saved?.phone ?? "")
  const [message, setMessage] = useState(saved?.message ?? "")
  const [repeat, setRepeat] = useState<RepeatRule["repeat"]>(
    saved?.repeat ?? "daily"
  )
  const [weekdays, setWeekdays] = useState(saved?.weekdays ?? ["monday"])
  const [day, setDay] = useState(saved?.day ?? 1)
  const [time, setTime] = useState(saved?.time ?? "09:00")
  const [end, setEnd] = useState<End>(
    saved?.max_sent ? "count" : saved?.end_date ? "date" : "never"
  )
  const [endDate, setEndDate] = useState(() =>
    saved?.end_date ? fromDay(saved.end_date) : inAMonth()
  )
  const [count, setCount] = useState(String(saved?.max_sent ?? 10))

  const max = /^\d{1,6}$/.test(count) ? Number(count) : 0
  const countError =
    end === "count" && max < 1
      ? t("Use a number of 1 or more.")
      : end === "count" && saved && max <= saved.sent
        ? t("Already sent {count} times, so use a higher number.", {
            count: saved.sent,
          })
        : undefined
  const daysError =
    repeat === "weekly" && weekdays.length === 0
      ? t("Pick at least one day.")
      : undefined

  const rule: RepeatRule = {
    repeat,
    weekdays: repeat === "weekly" ? weekdays : undefined,
    day: repeat === "monthly" ? day : undefined,
    time,
    time_zone: saved ? saved.time_zone : browserZone,
    end_date: end === "date" ? toDay(endDate) : undefined,
    max_sent: end === "count" ? max : undefined,
  }
  const valid = !countError && !daysError
  const preview = useQuery({
    queryKey: keys.device(deviceId, "repeating-preview", JSON.stringify(rule)),
    queryFn: () => device.previewRepeating(rule),
    enabled: valid,
    staleTime: 0,
    placeholderData: (previous) => previous,
  })
  const next = valid ? preview.data : undefined

  const save = useAction(
    () => {
      const body = {
        ...rule,
        phone: normalizeRecipient(to),
        message: message.trim(),
      }
      return saved
        ? device.updateRepeating(saved.id, body)
        : device.createRepeating(body)
    },
    {
      success: saved ? t("Changes saved") : t("Repeating message created"),
      invalidate: [keys.device(deviceId, "repeating")],
      onSuccess: onDone,
    }
  )

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate()
      }}
    >
      <FieldGroup>
        <RecipientField value={to} onChange={setTo} />
        <Field>
          <FieldLabel htmlFor={`${id}-message`}>{t("Message")}</FieldLabel>
          <Textarea
            id={`${id}-message`}
            className="max-h-60"
            value={message}
            onChange={(event) => setMessage(event.target.value)}
            required
          />
        </Field>
        <Choice
          label={t("Repeat")}
          options={REPEAT}
          value={repeat}
          onChange={setRepeat}
        />
        {repeat === "weekly" && (
          <Field data-invalid={!!daysError || undefined}>
            <FieldTitle id={`${id}-days`}>{t("Days")}</FieldTitle>
            <ToggleGroup
              aria-labelledby={`${id}-days`}
              variant="outline"
              className="flex-wrap"
              multiple
              value={weekdays}
              onValueChange={(days) =>
                setWeekdays(WEEKDAYS.filter((name) => days.includes(name)))
              }
            >
              {WEEKDAYS.map((name) => (
                <ToggleGroupItem
                  key={name}
                  value={name}
                  aria-label={LONG_DAYS[name]}
                  className="aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                >
                  {SHORT_DAYS[name]}
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
            {daysError && <FieldError>{daysError}</FieldError>}
          </Field>
        )}
        {repeat === "monthly" && (
          <Field>
            <FieldTitle>{t("Day of the month")}</FieldTitle>
            <div>
              <NumberSelect
                label={t("Day of the month")}
                items={DAYS_OF_MONTH}
                value={day}
                onChange={setDay}
              />
            </div>
            {day > 28 && (
              <FieldDescription>
                {t("In shorter months it goes out on the last day.")}
              </FieldDescription>
            )}
          </Field>
        )}
        <Field>
          <FieldTitle>{t("Time")}</FieldTitle>
          <TimeFields value={time} onChange={setTime} />
          {rule.time_zone !== browserZone && (
            <FieldDescription>
              {t("Time zone: {zone}", {
                zone: rule.time_zone || t("server time"),
              })}
            </FieldDescription>
          )}
        </Field>
        <Choice label={t("Ends")} options={END} value={end} onChange={setEnd} />
        {end === "date" && (
          <Field>
            <FieldLabel htmlFor={`${id}-end`}>{t("Last day")}</FieldLabel>
            <div className="flex">
              <DatePicker
                id={`${id}-end`}
                value={endDate}
                onChange={setEndDate}
              />
            </div>
          </Field>
        )}
        {end === "count" && (
          <Field data-invalid={!!countError || undefined}>
            <FieldLabel htmlFor={`${id}-count`}>
              {t("Number of messages")}
            </FieldLabel>
            <Input
              id={`${id}-count`}
              className="w-28"
              inputMode="numeric"
              value={count}
              aria-invalid={!!countError || undefined}
              onChange={(event) => setCount(event.target.value)}
            />
            {countError && <FieldError>{countError}</FieldError>}
          </Field>
        )}
        <Field>
          <FieldTitle>{t("Next times")}</FieldTitle>
          {next?.length ? (
            <ul className="flex flex-col gap-0.5 text-sm tabular-nums">
              {next.map((at) => (
                <li key={at}>{formatDateTime(at)}</li>
              ))}
            </ul>
          ) : (
            <FieldDescription>
              {next
                ? t("Never, because it ends before the first time.")
                : (preview.error?.message ?? "—")}
            </FieldDescription>
          )}
        </Field>
        <SubmitButton
          pending={save.isPending}
          disabled={
            !valid ||
            !!recipientError(to) ||
            !message.trim() ||
            next?.length === 0
          }
        >
          {saved ? t("Save") : t("Repeat message")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
