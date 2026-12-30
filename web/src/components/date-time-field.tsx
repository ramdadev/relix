import { CalendarIcon } from "lucide-react"
import { useId, useState } from "react"
import { enUS } from "react-day-picker/locale/en-US"
import { id as idID } from "react-day-picker/locale/id"

import { Button } from "@/components/ui/button"
import { Calendar } from "@/components/ui/calendar"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { language, t } from "@/i18n"
import { formatDate, formatDateTime } from "@/lib/format"

const numbers = (count: number) =>
  Array.from({ length: count }, (_, value) => ({
    value,
    label: String(value).padStart(2, "0"),
  }))

/** Names of days and months in the calendar. */
const CALENDAR_LOCALES = { en: enUS, id: idID }

const HOURS = numbers(24)
const MINUTES = numbers(60)

export function DateTimeField({
  label,
  value,
  error,
  onChange,
}: {
  label: string
  value: Date
  error?: string
  onChange: (value: Date) => void
}) {
  const id = useId()
  const iso = value.toISOString()

  const update = (change: (next: Date) => void) => {
    const next = new Date(value)
    change(next)
    onChange(next)
  }

  return (
    <Field data-invalid={!!error || undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <div className="flex flex-wrap items-center gap-2">
        <DatePicker
          id={id}
          value={value}
          invalid={!!error}
          onChange={(day) =>
            update((next) =>
              next.setFullYear(day.getFullYear(), day.getMonth(), day.getDate())
            )
          }
        />
        <TimeFields
          value={`${value.getHours()}:${value.getMinutes()}`}
          onChange={(time) => {
            const [hour, minute] = time.split(":").map(Number)
            update((next) => next.setHours(hour, minute))
          }}
        />
      </div>
      {error ? (
        <FieldError>{error}</FieldError>
      ) : (
        <FieldDescription>
          {t("{time}, your time.", { time: formatDateTime(iso) })}
        </FieldDescription>
      )}
    </Field>
  )
}

/** A day from today on. */
export function DatePicker({
  id,
  value,
  invalid,
  onChange,
}: {
  id: string
  value: Date
  invalid?: boolean
  onChange: (value: Date) => void
}) {
  const [open, setOpen] = useState(false)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            id={id}
            type="button"
            variant="outline"
            className="min-w-40 flex-1 justify-start"
            aria-invalid={invalid || undefined}
          />
        }
      >
        <CalendarIcon data-icon="inline-start" />
        {formatDate(value.toISOString())}
      </PopoverTrigger>
      <PopoverContent className="w-auto p-0" align="start">
        <Calendar
          mode="single"
          locale={CALENDAR_LOCALES[language]}
          required
          selected={value}
          defaultMonth={value}
          disabled={{ before: new Date() }}
          onSelect={(day) => {
            onChange(day)
            setOpen(false)
          }}
        />
      </PopoverContent>
    </Popover>
  )
}

/** A time such as 09:00. */
export function TimeFields({
  value,
  onChange,
}: {
  value: string
  onChange: (value: string) => void
}) {
  const [hour, minute] = value.split(":").map(Number)
  const change = (...parts: number[]) =>
    onChange(parts.map((part) => String(part).padStart(2, "0")).join(":"))
  return (
    <div className="flex items-center gap-1">
      <NumberSelect
        label={t("Hour")}
        items={HOURS}
        value={hour}
        onChange={(next) => change(next, minute)}
      />
      :
      <NumberSelect
        label={t("Minute")}
        items={MINUTES}
        value={minute}
        onChange={(next) => change(hour, next)}
      />
    </div>
  )
}

export function NumberSelect({
  label,
  items,
  value,
  onChange,
}: {
  label: string
  items: { value: number; label: string }[]
  value: number
  onChange: (value: number) => void
}) {
  return (
    <Select
      items={items}
      value={value}
      onValueChange={(next) => next !== null && onChange(next)}
    >
      <SelectTrigger aria-label={label} className="w-18 tabular-nums">
        <SelectValue />
      </SelectTrigger>
      <SelectContent
        alignItemWithTrigger={false}
        className="max-h-60 tabular-nums"
      >
        <SelectGroup>
          {items.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}
