import { useId } from "react"

import {
  Field,
  FieldContent,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldTitle,
} from "@/components/ui/field"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from "@/components/ui/input-group"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import { t } from "@/i18n"
import type { BroadcastSettings } from "@/lib/types"

/** The settings as they are typed. */
export type Pace = {
  minDelay: string
  maxDelay: string
  limited: boolean
  dailyLimit: string
  onlyHours: boolean
  from: string
  until: string
}

export const CAREFUL_PACE: Pace = {
  minDelay: "5",
  maxDelay: "15",
  limited: true,
  dailyLimit: "200",
  onlyHours: true,
  from: "08:00",
  until: "20:00",
}

const TIMES = Array.from({ length: 48 }, (_, half) => {
  const minutes = half % 2 ? "30" : "00"
  return `${String(Math.floor(half / 2)).padStart(2, "0")}:${minutes}`
})

const wholeNumber = (text: string) =>
  /^\d+$/.test(text.trim()) ? Number(text) : NaN

/** Checks the settings. What is wrong is in `errors`. */
export function readPace(pace: Pace) {
  const min_delay = wholeNumber(pace.minDelay)
  const max_delay = wholeNumber(pace.maxDelay)
  const daily_limit = pace.limited ? wholeNumber(pace.dailyLimit) : 0
  const settings: BroadcastSettings = {
    min_delay,
    max_delay,
    daily_limit,
    send_from: pace.onlyHours ? pace.from : "",
    send_until: pace.onlyHours ? pace.until : "",
    time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
  }
  const errors = {
    delay: !(min_delay >= 1 && max_delay >= min_delay && max_delay <= 3600)
      ? t("Use 1 to 3600 seconds, the shortest pause first.")
      : undefined,
    limit:
      pace.limited && !(daily_limit >= 1)
        ? t("Use a number of 1 or more.")
        : undefined,
    hours:
      pace.onlyHours && pace.from === pace.until
        ? t("Choose two different times.")
        : undefined,
  }
  return { settings, errors, valid: !Object.values(errors).some(Boolean) }
}

export function PaceFields({
  value,
  errors,
  onChange,
}: {
  value: Pace
  errors: ReturnType<typeof readPace>["errors"]
  onChange: (pace: Pace) => void
}) {
  const id = useId()
  const set = (change: Partial<Pace>) => onChange({ ...value, ...change })

  return (
    <FieldGroup>
      <Field data-invalid={!!errors.delay || undefined}>
        <FieldTitle>{t("Pause between messages")}</FieldTitle>
        <div className="flex flex-wrap items-center gap-2">
          <NumberInput
            label={t("Shortest pause")}
            unit={t("seconds")}
            value={value.minDelay}
            invalid={!!errors.delay}
            onChange={(minDelay) => set({ minDelay })}
          />
          <span className="text-sm text-muted-foreground">{t("to")}</span>
          <NumberInput
            label={t("Longest pause")}
            unit={t("seconds")}
            value={value.maxDelay}
            invalid={!!errors.delay}
            onChange={(maxDelay) => set({ maxDelay })}
          />
        </div>
        {errors.delay ? (
          <FieldError>{errors.delay}</FieldError>
        ) : (
          <FieldDescription>
            {t("Different each time, as when a person sends them.")}
          </FieldDescription>
        )}
      </Field>
      <Field data-invalid={!!errors.limit || undefined}>
        <Field orientation="horizontal">
          <FieldContent>
            <FieldLabel htmlFor={`${id}-limited`}>
              {t("Daily limit")}
            </FieldLabel>
            <FieldDescription>
              {t(
                "For all broadcasts of this number together. The rest goes out the next day."
              )}
            </FieldDescription>
          </FieldContent>
          <Switch
            id={`${id}-limited`}
            checked={value.limited}
            onCheckedChange={(limited) => set({ limited })}
          />
        </Field>
        {value.limited && (
          <div>
            <NumberInput
              label={t("Messages a day")}
              unit={t("a day")}
              value={value.dailyLimit}
              invalid={!!errors.limit}
              onChange={(dailyLimit) => set({ dailyLimit })}
            />
          </div>
        )}
        {errors.limit && <FieldError>{errors.limit}</FieldError>}
      </Field>
      <Field data-invalid={!!errors.hours || undefined}>
        <Field orientation="horizontal">
          <FieldContent>
            <FieldLabel htmlFor={`${id}-hours`}>
              {t("Only at certain hours")}
            </FieldLabel>
            <FieldDescription>
              {t("Outside them it waits. The times are in your time zone.")}
            </FieldDescription>
          </FieldContent>
          <Switch
            id={`${id}-hours`}
            checked={value.onlyHours}
            onCheckedChange={(onlyHours) => set({ onlyHours })}
          />
        </Field>
        {value.onlyHours && (
          <div className="flex items-center gap-2">
            <TimeSelect
              label={t("Send from")}
              value={value.from}
              onChange={(from) => set({ from })}
            />
            <span className="text-sm text-muted-foreground">{t("to")}</span>
            <TimeSelect
              label={t("Send until")}
              value={value.until}
              onChange={(until) => set({ until })}
            />
          </div>
        )}
        {errors.hours && <FieldError>{errors.hours}</FieldError>}
      </Field>
    </FieldGroup>
  )
}

function NumberInput({
  label,
  unit,
  value,
  invalid,
  onChange,
}: {
  label: string
  unit: string
  value: string
  invalid: boolean
  onChange: (value: string) => void
}) {
  return (
    <InputGroup className="w-36">
      <InputGroupInput
        aria-label={label}
        aria-invalid={invalid || undefined}
        inputMode="numeric"
        value={value}
        onChange={(event) => onChange(event.target.value)}
      />
      <InputGroupAddon align="inline-end">
        <InputGroupText>{unit}</InputGroupText>
      </InputGroupAddon>
    </InputGroup>
  )
}

function TimeSelect({
  label,
  value,
  onChange,
}: {
  label: string
  value: string
  onChange: (value: string) => void
}) {
  return (
    <Select value={value} onValueChange={(next) => next && onChange(next)}>
      <SelectTrigger aria-label={label} className="w-24 tabular-nums">
        <SelectValue />
      </SelectTrigger>
      <SelectContent
        alignItemWithTrigger={false}
        className="max-h-60 tabular-nums"
      >
        <SelectGroup>
          {TIMES.map((time) => (
            <SelectItem key={time} value={time}>
              {time}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}
