import { locale, numberFormat, t } from "@/i18n"
import type { Device } from "@/lib/types"

const GROUP_SUFFIX = "@g.us"
const USER_SUFFIX = "@s.whatsapp.net"

export const isGroupJid = (jid: string) => jid.endsWith(GROUP_SUFFIX)

/** Broadcast lists, status updates and channels can be read but not written to. */
export const canSendTo = (jid: string) =>
  /@(g\.us|s\.whatsapp\.net|lid)$/.test(jid)

export const jidUser = (jid: string) => jid.split("@")[0].split(":")[0]

export const toJid = (recipient: string) =>
  recipient.includes("@") ? recipient : recipient + USER_SUFFIX

export function formatPhone(value: string) {
  const user = jidUser(value)
  if (value.endsWith("@lid")) return t("Hidden number")
  return /^\d{7,15}$/.test(user) ? `+${user}` : user
}

/** What to call a linked number: its label, or the number itself. */
export const deviceName = (device: Pick<Device, "label" | "phone">) =>
  device.label || (device.phone ? formatPhone(device.phone) : t("New number"))

/** Strips separators from a phone number. JIDs pass through untouched. */
export function normalizeRecipient(value: string) {
  const trimmed = value.trim()
  return trimmed.includes("@") ? trimmed : trimmed.replace(/[\s()+.-]/g, "")
}

export function recipientError(value: string) {
  const recipient = normalizeRecipient(value)
  if (!recipient) return t("Enter a phone number or pick a group.")
  if (recipient.includes("@")) {
    return canSendTo(recipient)
      ? undefined
      : t("That isn't a valid WhatsApp ID.")
  }
  if (!/^\d+$/.test(recipient)) return t("Use digits only.")
  if (recipient.startsWith("0")) {
    return t("Start with the country code, for example 62812…")
  }
  if (recipient.length < 7 || recipient.length > 15) {
    return t("That doesn't look like a full phone number.")
  }
  return undefined
}

export function parsePhoneList(value: string) {
  const phones = value
    .split(/[\n,;]+/)
    .map(normalizeRecipient)
    .filter(Boolean)
  const unique = [...new Set(phones)]
  return {
    valid: unique.filter((phone) => !recipientError(phone)),
    invalid: unique.filter((phone) => recipientError(phone)),
  }
}

const timeFormat = new Intl.DateTimeFormat(locale, { timeStyle: "short" })
const dateFormat = new Intl.DateTimeFormat(locale, { dateStyle: "medium" })
const dateTimeFormat = new Intl.DateTimeFormat(locale, {
  dateStyle: "medium",
  timeStyle: "short",
})

export const formatTime = (iso: string) => timeFormat.format(new Date(iso))
export const formatDate = (iso: string) => dateFormat.format(new Date(iso))
export const formatDateTime = (iso: string) =>
  dateTimeFormat.format(new Date(iso))

export function formatDay(iso: string) {
  const day = new Date(iso)
  return day.toDateString() === new Date().toDateString()
    ? t("Today")
    : dateFormat.format(day)
}

const shortDateFormat = new Intl.DateTimeFormat(locale, {
  dateStyle: "short",
})

/** The time for today, the date for anything older. */
export function formatWhen(iso: string) {
  const date = new Date(iso)
  return date.toDateString() === new Date().toDateString()
    ? timeFormat.format(date)
    : shortDateFormat.format(date)
}

export const formatNumber = (value: number) => numberFormat.format(value)

export const isHexColor = (value: string) => /^[\da-f]{6}$/i.test(value)

export function formatBytes(bytes: number) {
  const units = ["B", "KB", "MB", "GB"]
  const step = bytes
    ? Math.min(Math.floor(Math.log10(bytes) / 3), units.length - 1)
    : 0
  return `${formatNumber(Number((bytes / 1000 ** step).toFixed(1)))} ${units[step]}`
}

/** Seconds as 1:05. */
export function formatDuration(seconds: number) {
  const whole = Math.floor(seconds)
  return `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, "0")}`
}
