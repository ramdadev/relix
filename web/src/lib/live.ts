import { useSyncExternalStore } from "react"

import { applyMessage, refreshChats, refreshMessages } from "@/lib/chats"
import { refreshContacts } from "@/lib/contacts"
import { announceMessage } from "@/lib/sound"
import { refreshStatuses, STATUS_CHAT } from "@/lib/statuses"
import type { LiveEvent } from "@/lib/types"

export type Presence = { available: boolean; time: string }

export type LiveState = {
  connection: "connecting" | "open" | "closed"
  presence: Record<string, Record<string, Presence>>
}

const MAX_RECONNECT_DELAY = 15_000

const EMPTY: LiveState = { connection: "connecting", presence: {} }

let state = EMPTY
const listeners = new Set<() => void>()

function update(next: Partial<LiveState>) {
  state = { ...state, ...next }
  listeners.forEach((listener) => listener())
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function useLive<T>(select: (state: LiveState) => T): T {
  return useSyncExternalStore(subscribe, () => select(state))
}

type HistoryAnswer = Extract<LiveEvent, { event: "history" }>
const historyListeners = new Set<(answer: HistoryAnswer) => void>()

/**
 * Waits until the phone has sent older messages for a chat and returns its answer,
 * or undefined when it doesn't answer in time.
 */
export function historyAnswer(
  deviceId: string,
  chat: string,
  signal: AbortSignal
) {
  return new Promise<HistoryAnswer | undefined>((resolve) => {
    const finish = (answer?: HistoryAnswer) => {
      historyListeners.delete(listen)
      resolve(answer)
    }
    const listen = (answer: HistoryAnswer) => {
      const { device_id, chats } = answer
      const concerns = chats.length === 0 || chats.includes(chat)
      if (device_id === deviceId && concerns) finish(answer)
    }
    historyListeners.add(listen)
    signal.addEventListener("abort", () => finish(), { once: true })
  })
}

function receive(event: LiveEvent) {
  switch (event.event) {
    case "presence":
      update({
        presence: {
          ...state.presence,
          [event.device_id]: {
            ...state.presence[event.device_id],
            [event.from]: { available: !!event.available, time: event.time },
          },
        },
      })
      break
    case "chat":
      if (event.message.chat === STATUS_CHAT) refreshStatuses(event.device_id)
      else {
        applyMessage(event.device_id, event.message)
        if (event.new) announceMessage(event.device_id, event.message)
      }
      break
    case "chats":
      if (event.device_id && (event.read || event.changed)) {
        refreshChats(event.device_id)
        if (event.changed) refreshContacts(event.device_id)
      } else refreshMessages(event.device_id)
      break
    case "history":
      historyListeners.forEach((listener) => listener(event))
      break
  }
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
  let dropped = false

  const open = () => {
    update({ connection: "connecting" })
    socket = new WebSocket(liveUrl(), "relix")
    socket.onopen = () => {
      attempts = 0
      update({ connection: "open" })
      if (dropped) refreshMessages()
    }
    socket.onmessage = (message) => receive(JSON.parse(message.data))
    socket.onclose = () => {
      if (stopped) return
      dropped = true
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
}
