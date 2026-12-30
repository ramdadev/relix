import { useSyncExternalStore } from "react"

import { isQuiet } from "@/lib/chats"
import { devicePath } from "@/lib/current-device"
import type { ChatMessage } from "@/lib/types"

const OFF_KEY = "relix_sound_off"
/** The message that one of the open tabs has dealt with. */
const LAST_KEY = "relix_sound_last"
const PAUSE = 1500

const listeners = new Set<() => void>()
let context: AudioContext | undefined
let playedAt = 0

const isOn = () => localStorage.getItem(OFF_KEY) === null

function subscribe(listener: () => void) {
  listeners.add(listener)
  window.addEventListener("storage", listener) // changed in another tab
  return () => {
    listeners.delete(listener)
    window.removeEventListener("storage", listener)
  }
}

export const useSound = () => useSyncExternalStore(subscribe, isOn)

export function setSound(on: boolean) {
  if (on) {
    localStorage.removeItem(OFF_KEY)
    play()
  } else localStorage.setItem(OFF_KEY, "1")
  listeners.forEach((listener) => listener())
}

// Browsers allow sound only after someone clicked or typed on the page.
function unlock() {
  context ??= new AudioContext()
  if (context.state !== "running") void context.resume()
}
window.addEventListener("pointerdown", unlock)
window.addEventListener("keydown", unlock)

/** Two short notes going up. */
function play() {
  if (context?.state !== "running") return
  for (const [index, pitch] of [784, 1175].entries()) {
    const start = context.currentTime + index * 0.11
    const tone = context.createOscillator()
    const volume = context.createGain()
    tone.frequency.value = pitch
    volume.gain.setValueAtTime(0, start)
    volume.gain.linearRampToValueAtTime(0.18, start + 0.01)
    volume.gain.exponentialRampToValueAtTime(0.001, start + 0.35)
    tone.connect(volume).connect(context.destination)
    tone.start(start)
    tone.stop(start + 0.36)
  }
}

const isReading = (deviceId: string, chat: string) =>
  document.hasFocus() &&
  window.location.pathname ===
    devicePath(deviceId, `inbox/${encodeURIComponent(chat)}`)

/** Plays the sound for a new message, in one tab, unless it is being read. */
export async function announceMessage(deviceId: string, message: ChatMessage) {
  if (message.from_me || !isOn()) return
  if (isReading(deviceId, message.chat)) {
    localStorage.setItem(LAST_KEY, message.id)
    return
  }
  if (context?.state !== "running") return // maybe another tab can
  // An unknown chat makes a sound rather than being missed.
  const quiet = await isQuiet(deviceId, message.chat).catch(() => false)
  if (quiet) return
  // Leaves a tab where the chat is open time to say so, and others a chance to be first.
  await new Promise((done) => setTimeout(done, 100 + Math.random() * 200))
  if (localStorage.getItem(LAST_KEY) === message.id) return
  localStorage.setItem(LAST_KEY, message.id)
  if (Date.now() - playedAt < PAUSE) return
  playedAt = Date.now()
  play()
}
