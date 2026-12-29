import type { AiChange, AiState } from "@/lib/types"

const sameUrl = (a: string, b: string) =>
  a.trim().replace(/\/+$/, "") === b.trim().replace(/\/+$/, "")

/** Leaves out undone edits, so the saved value shows again. */
export const withoutUndefined = (draft: AiChange): AiChange =>
  Object.fromEntries(
    Object.entries(draft).filter(([, value]) => value !== undefined)
  )

/** The saved settings with the unsaved edits on top. */
export function withDraft(state: AiState, draft: AiChange) {
  const provider = draft.provider ?? (state.provider || "anthropic")
  const values = { ...state, ...draft, provider }
  // The server forgets the key when it would go to another service.
  const sameService =
    provider === state.provider && sameUrl(values.base_url, state.base_url)
  const hasSavedKey = sameService && state.api_key_set
  const hasHeaders = sameService && state.headers.length > 0
  const needsKey = provider === "anthropic" || !values.base_url.trim()

  return {
    values,
    /** What to send: the edits, and the provider the form shows by default. */
    change: provider === state.provider ? draft : { ...draft, provider },
    sameService,
    hasSavedKey,
    keyRequired: needsKey && !hasSavedKey && !hasHeaders,
    ready:
      values.model.trim() !== "" &&
      (!needsKey || hasSavedKey || hasHeaders || !!draft.api_key?.trim()),
  }
}

export type CurrentAi = ReturnType<typeof withDraft>
