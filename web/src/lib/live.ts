import { useSyncExternalStore } from "react"

import type { LiveEvent } from "@/lib/types"

export type ChatMessage = {
  id: string
  /** False when the server didn't return an ID, so the message can't be acted on. */
  hasId: boolean
  chat: string
  sender: string
  senderName?: string
  fromMe: boolean
  text?: string
  mediaType?: LiveEvent["media_type"]
  mediaMime?: string
  quoted?: string
  reaction?: string
  edited?: boolean
  revoked?: boolean
  starred?: boolean
  pinned?: boolean
  time: string
}

export type Presence = { available: boolean; time: string }

export type LiveState = {
  connection: "connecting" | "open" | "closed"
  messages: Record<string, ChatMessage[]>
  presence: Record<string, Record<string, Presence>>
  lastRead: Record<string, string>
}

const STORAGE_KEY = "relix_live"
const MAX_MESSAGES_PER_DEVICE = 500
const MAX_RECONNECT_DELAY = 15_000

const EMPTY: LiveState = {
  connection: "connecting",
  messages: {},
  presence: {},
  lastRead: {},
}

function restore(): LiveState {
  try {
    const saved = sessionStorage.getItem(STORAGE_KEY)
    return saved ? { ...EMPTY, ...JSON.parse(saved) } : EMPTY
  } catch {
    return EMPTY
  }
}

let state = restore()
let saveTimer: number | undefined
const listeners = new Set<() => void>()

function save() {
  const { messages, lastRead } = state
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ messages, lastRead }))
  } catch {
    // Storage is full; the in-memory copy still works.
  }
}

function update(next: Partial<LiveState>) {
  state = { ...state, ...next }
  clearTimeout(saveTimer)
  saveTimer = window.setTimeout(save, 500)
  listeners.forEach((listener) => listener())
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function useLive<T>(select: (state: LiveState) => T): T {
  return useSyncExternalStore(subscribe, () => select(state))
}

const NO_MESSAGES: ChatMessage[] = []

export const useMessages = (deviceId: string) =>
  useLive((live) => live.messages[deviceId] ?? NO_MESSAGES)

const readKey = (deviceId: string, chat: string) => `${deviceId}|${chat}`

export function lastReadAt(live: LiveState, deviceId: string, chat: string) {
  return live.lastRead[readKey(deviceId, chat)] ?? ""
}

export function markChatRead(deviceId: string, chat: string, time: string) {
  if (lastReadAt(state, deviceId, chat) >= time) return
  update({ lastRead: { ...state.lastRead, [readKey(deviceId, chat)]: time } })
}

export function addMessage(deviceId: string, message: ChatMessage) {
  const current = state.messages[deviceId] ?? []
  if (current.some((existing) => existing.id === message.id)) return
  update({
    messages: {
      ...state.messages,
      [deviceId]: [...current, message].slice(-MAX_MESSAGES_PER_DEVICE),
    },
  })
}

export function addSentMessage(
  deviceId: string,
  chat: string,
  messageId: string | undefined,
  content: Pick<ChatMessage, "text" | "mediaType" | "quoted">
) {
  addMessage(deviceId, {
    ...content,
    id: messageId ?? `local-${Date.now()}`,
    hasId: Boolean(messageId),
    chat,
    sender: deviceId,
    fromMe: true,
    time: new Date().toISOString(),
  })
}

export function patchMessage(
  deviceId: string,
  id: string,
  patch: Partial<ChatMessage>
) {
  const current = state.messages[deviceId] ?? []
  update({
    messages: {
      ...state.messages,
      [deviceId]: current.map((message) =>
        message.id === id ? { ...message, ...patch } : message
      ),
    },
  })
}

function receive(event: LiveEvent) {
  const deviceId = event.device_id
  if (event.event === "presence") {
    update({
      presence: {
        ...state.presence,
        [deviceId]: {
          ...state.presence[deviceId],
          [event.from]: { available: !!event.available, time: event.time },
        },
      },
    })
    return
  }
  const sender = event.sender ?? event.from
  addMessage(deviceId, {
    id: event.message_id!,
    hasId: true,
    chat: event.chat ?? `${event.from}@s.whatsapp.net`,
    sender,
    senderName: event.push_name,
    fromMe: false,
    text: event.message || event.caption,
    mediaType: event.media_type,
    mediaMime: event.media_mime,
    time: event.time,
  })
}

export function liveUrl() {
  const url = new URL("/ws", window.location.href)
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:"
  return url.href
}

/** Opens the event stream and keeps it open. Returns a function that closes it. */
export function connectLive() {
  let socket: WebSocket
  let retryTimer: number | undefined
  let attempts = 0
  let stopped = false

  const open = () => {
    update({ connection: "connecting" })
    socket = new WebSocket(liveUrl(), "relix")
    socket.onopen = () => {
      attempts = 0
      update({ connection: "open" })
    }
    socket.onmessage = (message) => receive(JSON.parse(message.data))
    socket.onclose = () => {
      if (stopped) return
      update({ connection: "closed" })
      retryTimer = window.setTimeout(
        open,
        Math.min(1000 * 2 ** attempts++, MAX_RECONNECT_DELAY)
      )
    }
  }
  open()

  return () => {
    stopped = true
    clearTimeout(retryTimer)
    socket.close()
  }
}

export function clearLive() {
  update(EMPTY)
  sessionStorage.removeItem(STORAGE_KEY)
}
