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
  sending?: boolean
}

/** What was sent off, and not yet accepted by the server. */
type Outgoing = { message: string; files: DraftFile[]; replyTo?: ChatMessage }

const STORAGE_KEY = "relix_drafts"
const MAX_BYTES = 50 * 1024 * 1024
const MAX_FILES = 30

const EMPTY: Draft = { text: "", files: [], sending: false }
const drafts = new Map<string, Draft>(restore())
const outgoing = new Map<string, Outgoing[]>() // in the order they have to arrive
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
    // The first one is on its way. Those behind it would be lost in a reload.
    .map(([key, { text, replyTo }]) => {
      const waiting = (outgoing.get(key) ?? []).slice(1)
      return [key, { text: joinTexts(waiting, text), replyTo }] as const
    })
    .filter(([, { text, replyTo }]) => text || replyTo)
  try {
    sessionStorage.setItem(
      STORAGE_KEY,
      JSON.stringify(Object.fromEntries(texts))
    )
  } catch {
    // The storage is full; the draft still lasts until a reload.
  }
}

const joinTexts = (jobs: Outgoing[], text: string) =>
  [...jobs.map(({ message }) => message), text].filter(Boolean).join("\n")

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

/** Forgets what was being written to a chat, for when it is deleted. */
export function clearDraft(deviceId: string, chat: string) {
  const key = keyOf(deviceId, chat)
  getDraft(deviceId, chat).files.forEach(release)
  drafts.delete(key)
  outgoing.delete(key)
  save()
  listeners.forEach((listener) => listener())
}

/** Forgets all drafts, for when someone signs out. */
export function clearDrafts() {
  for (const { files } of drafts.values()) files.forEach(release)
  drafts.clear()
  outgoing.clear()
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
 * Sends what is written, and empties the box at once so the next message can be typed. Messages
 * to one chat go out one after the other. When one fails, it and those behind it come back.
 */
export async function sendDraft(deviceId: string, chat: string) {
  const key = keyOf(deviceId, chat)
  const draft = getDraft(deviceId, chat)
  const job: Outgoing = {
    message: draft.text.trim(),
    files: draft.files.filter(({ sending }) => !sending),
    replyTo: draft.replyTo,
  }
  if (!job.message && job.files.length === 0) return

  const queue = outgoing.get(key) ?? []
  queue.push(job)
  outgoing.set(key, queue)
  update(deviceId, chat, ({ files }) => ({
    text: "",
    files: files.map((file) => ({ ...file, sending: true })),
    replyTo: undefined,
    sending: true,
  }))
  if (queue.length > 1) return // the one being sent takes this one along

  try {
    while (queue.length > 0 && outgoing.get(key) === queue) {
      await sendJob(deviceId, chat, queue[0])
      queue.shift()
      save()
    }
  } catch (error) {
    if (outgoing.get(key) === queue) {
      update(deviceId, chat, ({ text, files, replyTo }) => ({
        text: joinTexts(queue, text),
        files: files.map((file) => ({ ...file, sending: false })),
        replyTo: replyTo ?? queue.find(({ replyTo }) => replyTo)?.replyTo,
      }))
    }
    throw error
  } finally {
    if (outgoing.get(key) === queue) {
      outgoing.delete(key)
      update(deviceId, chat, () => ({ sending: false }))
    }
  }
}

/**
 * Sends the files one by one and then the text, unless a file takes it along as its caption.
 * What was sent leaves the job, so after a failure nothing goes out twice.
 */
async function sendJob(deviceId: string, chat: string, job: Outgoing) {
  const api = () => deviceApi(deviceId, job.replyTo)
  while (job.files.length > 0) {
    const { id, file, kind } = job.files[0]
    const caption = kind === "audio" ? "" : job.message
    await api().sendMedia(kind, chat, { file }, { caption })
    job.files.shift()
    removeDraftFile(deviceId, chat, id)
    if (caption) job.message = ""
    job.replyTo = undefined
  }
  if (job.message) await api().sendText({ phone: chat, message: job.message })
}
