import { useSyncExternalStore } from "react"

/** `setup` means nobody has chosen the master password yet. */
export type AuthState =
  | { status: "loading" | "signed-in" | "signed-out" }
  | { status: "setup"; needsApiKey: boolean }
  | { status: "error"; message: string }

let state: AuthState = { status: "loading" }
const listeners = new Set<() => void>()

export function setAuth(next: AuthState) {
  state = next
  listeners.forEach((listener) => listener())
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export const useAuth = () => useSyncExternalStore(subscribe, () => state)
