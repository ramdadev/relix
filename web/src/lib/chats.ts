import {
  useInfiniteQuery,
  useQueries,
  useQuery,
  type InfiniteData,
} from "@tanstack/react-query"

import { deviceApi } from "@/lib/api"
import { keys, queryClient } from "@/lib/queries"
import type { ChatMessage, MessagePage } from "@/lib/types"

const REFRESH_DELAY = 300

const chatsKey = (deviceId: string) => keys.device(deviceId, "chats")
export const threadKey = (deviceId: string, chat: string) =>
  keys.device(deviceId, "messages", chat)

const chatsQuery = (deviceId: string) => ({
  queryKey: chatsKey(deviceId),
  queryFn: deviceApi(deviceId).chats,
})

export const useChats = (deviceId: string | undefined) =>
  useQuery({ ...chatsQuery(deviceId ?? ""), enabled: Boolean(deviceId) })

/** The chats of several numbers together, the most recent first. */
export const useAllChats = (deviceIds: string[]) =>
  useQueries({
    queries: deviceIds.map(chatsQuery),
    combine: (results) => ({
      isPending: results.some((result) => result.isPending),
      chats: results
        .flatMap(({ data = [] }, index) =>
          data.map((chat) => ({ ...chat, deviceId: deviceIds[index] }))
        )
        .toSorted((a, b) =>
          b.last_message.time.localeCompare(a.last_message.time)
        ),
    }),
  })

/** Whether WhatsApp keeps quiet about new messages in this chat. */
export async function isQuiet(deviceId: string, chat: string) {
  const chats = await queryClient.ensureQueryData(chatsQuery(deviceId))
  const known = chats.find((item) => item.chat === chat)
  return Boolean(known && (known.muted || known.archived))
}

type Thread = InfiniteData<MessagePage, string | undefined>

/** The messages of a chat, oldest first. The next page holds older ones. */
export const useThread = (deviceId: string, chat: string) =>
  useInfiniteQuery({
    queryKey: threadKey(deviceId, chat),
    queryFn: ({ pageParam }) => deviceApi(deviceId).messages(chat, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) =>
      page.has_more ? page.messages[0]?.id : undefined,
    select: ({ pages }: Thread) =>
      pages.toReversed().flatMap((page) => page.messages),
  })

/** Puts a new or changed message in the thread, if that was loaded. */
export function applyMessage(deviceId: string, message: ChatMessage) {
  const queryKey = threadKey(deviceId, message.chat)
  queryClient.setQueryData<Thread>(queryKey, (thread) => {
    if (!thread) return thread
    const known = thread.pages.some((page) =>
      page.messages.some(({ id }) => id === message.id)
    )
    return {
      ...thread,
      pages: thread.pages.map((page, index) => {
        if (known) {
          return {
            ...page,
            messages: page.messages.map((current) =>
              current.id === message.id ? message : current
            ),
          }
        }
        if (index > 0) return page
        // A message can arrive late, so it isn't always the last one.
        const position =
          page.messages.findLastIndex(({ time }) => time <= message.time) + 1
        if (position === 0 && page.has_more) return page
        return {
          ...page,
          messages: page.messages.toSpliced(position, 0, message),
        }
      }),
    }
  })
  // A response that is under way may have been read before this message.
  if (queryClient.isFetching({ queryKey })) {
    queryClient.invalidateQueries({ queryKey })
  }
  refreshChats(deviceId)
}

const timers = new Map<string, number>()

/** Reloads the chat list soon, once for a burst of messages. */
export function refreshChats(deviceId: string) {
  if (timers.has(deviceId)) return
  timers.set(
    deviceId,
    window.setTimeout(() => {
      timers.delete(deviceId)
      queryClient.invalidateQueries({ queryKey: chatsKey(deviceId) })
    }, REFRESH_DELAY)
  )
}

/** Reloads everything after events may have been missed. */
export function refreshMessages(deviceId?: string) {
  queryClient.invalidateQueries({
    predicate: ({ queryKey: [scope, id, kind] }) =>
      scope === "device" &&
      (!deviceId || id === deviceId) &&
      ["chats", "contacts", "messages", "statuses"].includes(String(kind)),
  })
}
