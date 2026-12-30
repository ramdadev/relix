import {
  ArrowLeftIcon,
  HistoryIcon,
  InfoIcon,
  MessageSquareIcon,
  PaperclipIcon,
  SendHorizontalIcon,
  UsersIcon,
  XIcon,
} from "lucide-react"
import {
  Component,
  createRef,
  Fragment,
  useEffect,
  useState,
  useSyncExternalStore,
} from "react"
import { Link } from "react-router"

import { ChatLabels } from "@/components/chat-label"
import { ContactAvatar } from "@/components/contact-avatar"
import { EmptyState, QueryState } from "@/components/query-state"
import { Button } from "@/components/ui/button"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupText,
  InputGroupTextarea,
} from "@/components/ui/input-group"
import { ItemContent, ItemDescription, ItemTitle } from "@/components/ui/item"
import { Marker, MarkerContent } from "@/components/ui/marker"
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerProvider,
  MessageScrollerViewport,
} from "@/components/ui/message-scroller"
import { Spinner } from "@/components/ui/spinner"
import { t } from "@/i18n"
import { deviceApi } from "@/lib/api"
import { threadKey, useChats, useThread } from "@/lib/chats"
import { devicePath } from "@/lib/current-device"
import { canSendTo, formatDay, formatPhone, isGroupJid } from "@/lib/format"
import { historyAnswer, useLive } from "@/lib/live"
import { messagePreview } from "@/lib/message-preview"
import { useAction, useDeviceApi, useHistorySettings } from "@/lib/queries"
import type { ChatMessage } from "@/lib/types"
import { ChatAiDialog } from "@/pages/inbox/chat-ai-dialog"
import { ChatDialog } from "@/components/chat-dialog"
import { ChatMenu } from "@/pages/inbox/chat-menu"
import { MessageRow } from "@/pages/inbox/message-row"
import { useChatName } from "@/lib/use-chat-name"

const GROUP_GAP = 5 * 60_000

type MessageRun = { day: string; newDay: boolean; messages: ChatMessage[] }

/** Joins messages one person sent within a few minutes of each other. */
function groupMessages(messages: ChatMessage[]) {
  const runs: MessageRun[] = []
  for (const message of messages) {
    const day = formatDay(message.time)
    const run = runs.at(-1)
    const last = run?.messages.at(-1)
    if (
      run?.day === day &&
      last?.sender === message.sender &&
      last.from_me === message.from_me &&
      Date.parse(message.time) - Date.parse(last.time) < GROUP_GAP
    ) {
      run.messages.push(message)
    } else {
      runs.push({ day, newDay: run?.day !== day, messages: [message] })
    }
  }
  return runs
}

const isVisible = () => document.visibilityState === "visible"

function onVisibilityChange(listener: () => void) {
  document.addEventListener("visibilitychange", listener)
  return () => document.removeEventListener("visibilitychange", listener)
}

/** Resets the unread count while the chat is on screen. */
function useReadChat(deviceId: string, chat: string) {
  const { data: chats } = useChats(deviceId)
  const unread = chats?.find((item) => item.chat === chat)?.unread ?? 0
  const visible = useSyncExternalStore(onVisibilityChange, isVisible)

  useEffect(() => {
    if (!unread || !visible) return
    deviceApi(deviceId)
      .readChat(chat)
      .catch(() => {
        // The count stays; the next message or visit tries again.
      })
  }, [deviceId, chat, unread, visible])
}

export function Thread({ deviceId, chat }: { deviceId: string; chat: string }) {
  const thread = useThread(deviceId, chat)
  const name = useChatName(deviceId)(chat)
  const [replyTo, setReplyTo] = useState<ChatMessage>()
  useReadChat(deviceId, chat)

  return (
    <div className="flex h-full flex-col">
      <ThreadHeader deviceId={deviceId} chat={chat} name={name} />
      <div className="min-h-0 flex-1 bg-card">
        {thread.data?.length ? (
          <MessageScrollerProvider autoScroll defaultScrollPosition="end">
            <MessageScroller>
              <MessageScrollerViewport preserveScrollOnPrepend={false}>
                <MessageScrollerContent className="gap-3 px-2 py-4">
                  <MessageScrollerItem messageId="older">
                    <KeepPosition firstId={thread.data[0].id}>
                      <OlderMessages
                        deviceId={deviceId}
                        chat={chat}
                        thread={thread}
                      />
                    </KeepPosition>
                  </MessageScrollerItem>
                  {groupMessages(thread.data).map(
                    ({ day, newDay, messages }) => (
                      <Fragment key={messages[0].id}>
                        {newDay && (
                          <MessageScrollerItem messageId={`day-${day}`}>
                            <Marker variant="separator">
                              <MarkerContent>{day}</MarkerContent>
                            </Marker>
                          </MessageScrollerItem>
                        )}
                        {/* The padding leaves room for the tails, which would be cut off outside it. */}
                        <MessageScrollerItem
                          messageId={messages[0].id}
                          className="px-3"
                        >
                          <MessageRow
                            deviceId={deviceId}
                            messages={messages}
                            onReply={setReplyTo}
                          />
                        </MessageScrollerItem>
                      </Fragment>
                    )
                  )}
                </MessageScrollerContent>
              </MessageScrollerViewport>
              <MessageScrollerButton />
            </MessageScroller>
          </MessageScrollerProvider>
        ) : (
          <div className="h-full p-4">
            <QueryState query={thread} rows={5}>
              {() => (
                <EmptyState
                  icon={MessageSquareIcon}
                  title={t("No messages yet")}
                  description={t(
                    "Relix has nothing from this chat. New messages appear here."
                  )}
                />
              )}
            </QueryState>
          </div>
        )}
      </div>
      {canSendTo(chat) ? (
        <Composer
          deviceId={deviceId}
          chat={chat}
          replyTo={replyTo}
          onReplyDone={() => setReplyTo(undefined)}
        />
      ) : (
        <Marker className="justify-center border-t bg-card p-4">
          <MarkerContent>{t("You can't reply here.")}</MarkerContent>
        </Marker>
      )}
    </div>
  )
}

/**
 * Keeps what you are reading in place when older messages are added above it. The scroller
 * can't, because the first group and its date change along. Only a class can measure the page
 * right before it is updated.
 */
class KeepPosition extends Component<{
  firstId: string
  children: React.ReactNode
}> {
  root = createRef<HTMLDivElement>()

  viewport() {
    return this.root.current?.closest("[data-slot=message-scroller-viewport]")
  }

  getSnapshotBeforeUpdate(previous: { firstId: string }) {
    const viewport = this.viewport()
    if (!viewport || previous.firstId === this.props.firstId) return null
    return viewport.scrollHeight - viewport.scrollTop
  }

  componentDidUpdate(_props: unknown, _state: unknown, toEnd: number | null) {
    const viewport = this.viewport()
    if (viewport && toEnd !== null) {
      viewport.scrollTop = viewport.scrollHeight - toEnd
    }
  }

  render() {
    return <div ref={this.root}>{this.props.children}</div>
  }
}

// The server asks a second time when the first request brings nothing.
const PHONE_TIMEOUT = 45_000

/** Loads earlier messages: first the stored ones, then from the phone. */
function OlderMessages({
  deviceId,
  chat,
  thread,
}: {
  deviceId: string
  chat: string
  thread: ReturnType<typeof useThread>
}) {
  const device = useDeviceApi(deviceId)
  const settings = useHistorySettings()
  const [asking, setAsking] = useState(false)
  const [note, setNote] = useState<string>()

  async function askPhone() {
    // Listen first, so a quick answer isn't missed.
    const waiting = new AbortController()
    const answer = historyAnswer(deviceId, chat, waiting.signal)
    try {
      await device.requestHistory(chat)
      window.setTimeout(() => waiting.abort(), PHONE_TIMEOUT)
      return await answer
    } finally {
      waiting.abort()
    }
  }

  async function load() {
    setNote(undefined)
    if (thread.hasNextPage) {
      await thread.fetchNextPage()
      return
    }
    setAsking(true)
    try {
      const answer = await askPhone()
      if (!answer) {
        setNote(
          t("The phone didn't answer. Check that it's online, then retry.")
        )
      } else if (answer.added === 0) {
        const { save, days } = settings.data ?? { save: true, days: 0 }
        setNote(
          !save
            ? t(
                "Nothing to add. Message history is off, so older messages aren't kept."
              )
            : days > 0
              ? t(
                  "Nothing to add. Relix keeps messages for {period}. To load older ones, choose a longer time with the clock button in the inbox.",
                  { period: t("{count} days", { count: days }) }
                )
              : answer.status === "no_access"
                ? t(
                    "The phone has older messages, but doesn't share them with linked devices."
                  )
                : answer.status === "end"
                  ? t("The phone has no older messages.")
                  : t(
                      "The phone sent no older messages. To get them, remove this number in Devices and link it again."
                    )
        )
      } else {
        await thread.refetch() // finds out that there is a next page now
        await thread.fetchNextPage()
      }
    } catch (error) {
      setNote(error instanceof Error ? error.message : t("That didn't work."))
    } finally {
      setAsking(false)
    }
  }

  const pending = asking || thread.isFetchingNextPage
  return (
    <div className="flex flex-col items-center gap-2 text-center">
      <Button variant="outline" size="sm" disabled={pending} onClick={load}>
        {pending ? (
          <Spinner data-icon="inline-start" />
        ) : (
          <HistoryIcon data-icon="inline-start" />
        )}
        {asking ? t("Asking the phone…") : t("Load older messages")}
      </Button>
      {note && (
        <p role="status" className="text-xs text-muted-foreground">
          {note}
        </p>
      )}
    </div>
  )
}

function ThreadHeader({
  deviceId,
  chat,
  name,
}: {
  deviceId: string
  chat: string
  name: string
}) {
  const presence = useLive(
    (live) => live.presence[deviceId]?.[chat.split("@")[0]]
  )

  const known = useChats(deviceId).data?.find((item) => item.chat === chat)

  const phone = formatPhone(chat)
  const detail = isGroupJid(chat)
    ? t("Group")
    : presence
      ? presence.available
        ? t("Online")
        : t("Offline")
      : phone !== name
        ? phone
        : undefined

  return (
    <header className="flex items-center gap-3 border-b bg-card px-4 py-3">
      <Button
        variant="ghost"
        size="icon-sm"
        className="md:hidden"
        aria-label={t("Back to conversations")}
        render={<Link to={devicePath(deviceId)} />}
        nativeButton={false}
      >
        <ArrowLeftIcon />
      </Button>
      <ContactAvatar
        jid={chat}
        name={name}
        icon={isGroupJid(chat) ? UsersIcon : undefined}
      />
      <ItemContent className="min-w-0 gap-0">
        <ItemTitle className="block max-w-full truncate">{name}</ItemTitle>
        {detail && (
          <ItemDescription className="truncate text-xs">
            {detail}
          </ItemDescription>
        )}
      </ItemContent>
      {known && known.labels.length > 0 && (
        <span className="hidden max-w-[50%] lg:block">
          <ChatLabels labels={known.labels} />
        </span>
      )}
      {canSendTo(chat) && (
        <ChatAiDialog key={chat} deviceId={deviceId} chat={chat} />
      )}
      {known && <ChatDialog deviceId={deviceId} chat={known} />}
      {known && <ChatMenu deviceId={deviceId} chat={known} />}
      {isGroupJid(chat) && (
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("Group details")}
          title={t("Group details")}
          render={
            <Link
              to={devicePath(deviceId, `groups/${encodeURIComponent(chat)}`)}
            />
          }
          nativeButton={false}
        >
          <InfoIcon />
        </Button>
      )}
    </header>
  )
}

function Composer({
  deviceId,
  chat,
  replyTo,
  onReplyDone,
}: {
  deviceId: string
  chat: string
  replyTo?: ChatMessage
  onReplyDone: () => void
}) {
  const device = useDeviceApi(deviceId)
  const [text, setText] = useState("")
  const send = useAction(
    (message: string) =>
      device.sendText({
        phone: chat,
        message,
        quoted_id: replyTo?.id,
        quoted_sender: replyTo?.sender,
      }),
    {
      invalidate: [threadKey(deviceId, chat)],
      onSuccess: () => {
        setText("")
        onReplyDone()
      },
    }
  )

  const ready = text.trim() !== "" && !send.isPending
  const submit = () => ready && send.mutate(text.trim())

  return (
    <form
      className="border-t bg-card p-3"
      onSubmit={(event) => {
        event.preventDefault()
        submit()
      }}
    >
      <InputGroup className="h-auto">
        {replyTo && (
          <InputGroupAddon align="block-start">
            <InputGroupText className="min-w-0 flex-1">
              <span className="truncate">
                {t("Replying to: {text}", { text: messagePreview(replyTo) })}
              </span>
            </InputGroupText>
            <InputGroupButton
              size="icon-xs"
              aria-label={t("Cancel reply")}
              onClick={onReplyDone}
            >
              <XIcon />
            </InputGroupButton>
          </InputGroupAddon>
        )}
        <InputGroupTextarea
          aria-label={t("Message")}
          placeholder={t("Write a message")}
          rows={1}
          className="max-h-40 min-h-10"
          value={text}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            if (
              event.key === "Enter" &&
              !event.shiftKey &&
              !event.nativeEvent.isComposing
            ) {
              event.preventDefault()
              submit()
            }
          }}
        />
        <InputGroupAddon align="block-end" className="justify-between">
          <InputGroupButton
            size="icon-sm"
            aria-label={t("Send a file or another message type")}
            render={
              <Link
                to={`${devicePath(deviceId, "send")}?${new URLSearchParams({ to: chat, type: "image" })}`}
              />
            }
            nativeButton={false}
          >
            <PaperclipIcon />
          </InputGroupButton>
          <InputGroupButton
            type="submit"
            variant="default"
            size="icon-sm"
            aria-label={t("Send")}
            disabled={!ready}
          >
            {send.isPending ? <Spinner /> : <SendHorizontalIcon />}
          </InputGroupButton>
        </InputGroupAddon>
      </InputGroup>
    </form>
  )
}
