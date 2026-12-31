import { useSyncExternalStore } from "react"

import { t } from "@/i18n"
import { deviceApi } from "@/lib/api"
import { toPhoto } from "@/lib/image"
import type { ChatMessage } from "@/lib/types"

/** What is being written to a chat. It lives outside the page, so it stays when you switch chats. */
export type Draft = {
  text: string
  files: DraftFile[]
  replyTo?: ChatMessage
  sending: boolean
}

export type DraftFile = {
  id: string
  file: File
  kind: "image" | "video" | "audio" | "document"
  /** Shows a photo; released when the file leaves the draft. */
  url?: string
}

const STORAGE_KEY = "relix_drafts"
const MAX_BYTES = 50 * 1024 * 1024
const MAX_FILES = 30

const EMPTY: Draft = { text: "", files: [], sending: false }
const drafts = new Map<string, Draft>(restore())
const listeners = new Set<() => void>()

const keyOf = (deviceId: string, chat: string) => `${deviceId}/${chat}`

/** Texts survive a reload of this tab, and are gone when it is closed. */
function restore(): [string, Draft][] {
  try {
    const saved: Record<string, Partial<Draft>> = JSON.parse(
      sessionStorage.getItem(STORAGE_KEY) ?? "{}"
    )
    return Object.entries(saved).map(([key, draft]) => [
      key,
      { ...EMPTY, ...draft },
    ])
  } catch {
    return []
  }
}

function save() {
  const texts = [...drafts]
    .filter(([, { text, replyTo }]) => text || replyTo)
    .map(([key, { text, replyTo }]) => [key, { text, replyTo }])
  try {
    sessionStorage.setItem(
      STORAGE_KEY,
      JSON.stringify(Object.fromEntries(texts))
    )
  } catch {
    // The storage is full; the draft still lasts until a reload.
  }
}

const getDraft = (deviceId: string, chat: string) =>
  drafts.get(keyOf(deviceId, chat)) ?? EMPTY

function update(
  deviceId: string,
  chat: string,
  change: (draft: Draft) => Partial<Draft>
) {
  const before = getDraft(deviceId, chat)
  const next = { ...before, ...change(before) }
  if (next.text || next.files.length || next.replyTo || next.sending) {
    drafts.set(keyOf(deviceId, chat), next)
  } else {
    drafts.delete(keyOf(deviceId, chat))
  }
  save()
  listeners.forEach((listener) => listener())
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export const useDraft = (deviceId: string, chat: string) =>
  useSyncExternalStore(subscribe, () => getDraft(deviceId, chat))

export const setDraftText = (deviceId: string, chat: string, text: string) =>
  update(deviceId, chat, () => ({ text }))

export const setDraftReply = (
  deviceId: string,
  chat: string,
  replyTo?: ChatMessage
) => update(deviceId, chat, () => ({ replyTo }))

/** Forgets all drafts, for when someone signs out. */
export function clearDrafts() {
  for (const { files } of drafts.values()) files.forEach(release)
  drafts.clear()
  save()
  listeners.forEach((listener) => listener())
}

function release({ url }: DraftFile) {
  if (url) URL.revokeObjectURL(url)
}

// What WhatsApp shows in the chat. It sends anything else fine too, as a document.
const PLAYABLE: Record<string, DraftFile["kind"]> = {
  "image/jpeg": "image",
  "image/png": "image",
  "video/mp4": "video",
  "audio/mpeg": "audio",
  "audio/mp4": "audio",
  "audio/x-m4a": "audio",
  "audio/aac": "audio",
  "audio/ogg": "audio",
}
const CONVERTIBLE = ["image/webp", "image/avif", "image/bmp"]

async function toDraftFile(file: File, asDocument: boolean) {
  let kind = asDocument ? "document" : (PLAYABLE[file.type] ?? "document")
  if (!asDocument && CONVERTIBLE.includes(file.type)) {
    try {
      file = await toPhoto(file)
      kind = "image"
    } catch {
      // It goes out as it is.
    }
  }
  const draftFile: DraftFile = {
    id: crypto.randomUUID?.() ?? `${Math.random()}`,
    file,
    kind,
  }
  if (kind === "image") draftFile.url = URL.createObjectURL(file)
  return draftFile
}

/** Adds files to a draft, and throws when some of them can't be sent. */
export async function addDraftFiles(
  deviceId: string,
  chat: string,
  files: File[],
  asDocument = false
) {
  const fitting = files.filter(({ size }) => size <= MAX_BYTES)
  const room = MAX_FILES - getDraft(deviceId, chat).files.length
  const added = await Promise.all(
    fitting.slice(0, room).map((file) => toDraftFile(file, asDocument))
  )
  update(deviceId, chat, (draft) => ({ files: [...draft.files, ...added] }))
  const large = files.find(({ size }) => size > MAX_BYTES)
  if (large) {
    throw new Error(t("{name} is over the 50 MB limit.", { name: large.name }))
  }
  if (fitting.length > room) {
    throw new Error(
      t("You can send {max} files at a time.", { max: MAX_FILES })
    )
  }
}

export const removeDraftFile = (deviceId: string, chat: string, id: string) =>
  update(deviceId, chat, ({ files }) => {
    files.filter((item) => item.id === id).forEach(release)
    return { files: files.filter((item) => item.id !== id) }
  })

/**
 * Sends the files one by one and then the text, unless a file takes it along as its caption.
 * What was sent leaves the draft at once, so after a failure nothing goes out twice.
 */
export async function sendDraft(deviceId: string, chat: string) {
  const { text, files, replyTo, sending } = getDraft(deviceId, chat)
  let message = text.trim()
  if (sending || (!message && files.length === 0)) return
  let quoted = replyTo

  const api = () => deviceApi(deviceId, quoted)
  const sent = (withText: boolean) => {
    const reply = quoted
    quoted = undefined
    if (withText) message = ""
    update(deviceId, chat, (draft) => ({
      // Leave alone what was written in the meantime.
      text: withText && draft.text === text ? "" : draft.text,
      replyTo: draft.replyTo?.id === reply?.id ? undefined : draft.replyTo,
    }))
  }

  update(deviceId, chat, () => ({ sending: true }))
  try {
    for (const { id, file, kind } of files) {
      const caption = kind === "audio" ? "" : message
      await api().sendMedia(kind, chat, { file }, { caption })
      removeDraftFile(deviceId, chat, id)
      sent(caption !== "")
    }
    if (message) {
      await api().sendText({ phone: chat, message })
      sent(true)
    }
  } finally {
    update(deviceId, chat, () => ({ sending: false }))
  }
}
