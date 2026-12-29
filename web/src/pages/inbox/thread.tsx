import {
  ArrowLeftIcon,
  EllipsisIcon,
  KeyboardIcon,
  KeyboardOffIcon,
  MessageSquareIcon,
  PaperclipIcon,
  SendHorizontalIcon,
  UsersIcon,
  XIcon,
} from "lucide-react"
import { Fragment, useEffect, useState } from "react"
import { Link } from "react-router"

import { ContactAvatar } from "@/components/contact-avatar"
import { EmptyState } from "@/components/query-state"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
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
import { devicePath } from "@/lib/current-device"
import { canSendTo, formatDay, formatPhone, isGroupJid } from "@/lib/format"
import {
  addSentMessage,
  markChatRead,
  useLive,
  useMessages,
  type ChatMessage,
} from "@/lib/live"
import { messagePreview } from "@/lib/message-preview"
import { useAction, useDeviceApi } from "@/lib/queries"
import { MessageRow } from "@/pages/inbox/message-row"
import { useChatName } from "@/pages/inbox/use-chat-name"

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
      last.fromMe === message.fromMe &&
      Date.parse(message.time) - Date.parse(last.time) < GROUP_GAP
    ) {
      run.messages.push(message)
    } else {
      runs.push({ day, newDay: run?.day !== day, messages: [message] })
    }
  }
  return runs
}

export function Thread({ deviceId, chat }: { deviceId: string; chat: string }) {
  const allMessages = useMessages(deviceId)
  const messages = allMessages.filter((message) => message.chat === chat)
  const name = useChatName(deviceId)(chat)
  const [replyTo, setReplyTo] = useState<ChatMessage>()
  const lastTime = messages.findLast((message) => !message.fromMe)?.time

  useEffect(() => {
    if (lastTime) markChatRead(deviceId, chat, lastTime)
  }, [deviceId, chat, lastTime])

  return (
    <div className="flex h-full flex-col">
      <ThreadHeader deviceId={deviceId} chat={chat} name={name} />
      <div className="min-h-0 flex-1 bg-card">
        {messages.length === 0 ? (
          <EmptyState
            icon={MessageSquareIcon}
            title="No messages in this session"
            description="Earlier messages aren't available. New ones appear here."
          />
        ) : (
          <MessageScrollerProvider autoScroll defaultScrollPosition="end">
            <MessageScroller>
              <MessageScrollerViewport>
                <MessageScrollerContent className="gap-6 p-4">
                  {groupMessages(messages).map(({ day, newDay, messages }) => (
                    <Fragment key={messages[0].id}>
                      {newDay && (
                        <MessageScrollerItem messageId={`day-${day}`}>
                          <Marker variant="separator">
                            <MarkerContent>{day}</MarkerContent>
                          </Marker>
                        </MessageScrollerItem>
                      )}
                      <MessageScrollerItem messageId={messages[0].id}>
                        <MessageRow
                          deviceId={deviceId}
                          messages={messages}
                          onReply={setReplyTo}
                        />
                      </MessageScrollerItem>
                    </Fragment>
                  ))}
                </MessageScrollerContent>
              </MessageScrollerViewport>
              <MessageScrollerButton />
            </MessageScroller>
          </MessageScrollerProvider>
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
          <MarkerContent>You can&apos;t reply here.</MarkerContent>
        </Marker>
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
  const device = useDeviceApi(deviceId)
  const presence = useLive(
    (live) => live.presence[deviceId]?.[chat.split("@")[0]]
  )
  const typing = useAction((action: "composing" | "paused") =>
    device.setTyping(chat, action)
  )

  const phone = formatPhone(chat)
  const detail = isGroupJid(chat)
    ? "Group"
    : presence
      ? presence.available
        ? "Online"
        : "Offline"
      : phone !== name
        ? phone
        : undefined

  return (
    <header className="flex items-center gap-3 border-b bg-card px-4 py-3">
      <Button
        variant="ghost"
        size="icon-sm"
        className="md:hidden"
        aria-label="Back to conversations"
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
      {canSendTo(chat) && (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label="Chat actions"
              />
            }
          >
            <EllipsisIcon />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="min-w-48">
            <DropdownMenuGroup>
              {isGroupJid(chat) && (
                <DropdownMenuItem
                  render={
                    <Link
                      to={devicePath(
                        deviceId,
                        `groups/${encodeURIComponent(chat)}`
                      )}
                    />
                  }
                >
                  <UsersIcon />
                  Group details
                </DropdownMenuItem>
              )}
              <DropdownMenuItem onClick={() => typing.mutate("composing")}>
                <KeyboardIcon />
                Show “typing…”
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => typing.mutate("paused")}>
                <KeyboardOffIcon />
                Stop “typing…”
              </DropdownMenuItem>
            </DropdownMenuGroup>
          </DropdownMenuContent>
        </DropdownMenu>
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
      onSuccess: ({ message_id }, message) => {
        addSentMessage(deviceId, chat, message_id, {
          text: message,
          quoted: replyTo && messagePreview(replyTo),
        })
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
                Replying to: {messagePreview(replyTo)}
              </span>
            </InputGroupText>
            <InputGroupButton
              size="icon-xs"
              aria-label="Cancel reply"
              onClick={onReplyDone}
            >
              <XIcon />
            </InputGroupButton>
          </InputGroupAddon>
        )}
        <InputGroupTextarea
          aria-label="Message"
          placeholder="Write a message"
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
            aria-label="Send a file or another message type"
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
            aria-label="Send"
            disabled={!ready}
          >
            {send.isPending ? <Spinner /> : <SendHorizontalIcon />}
          </InputGroupButton>
        </InputGroupAddon>
      </InputGroup>
    </form>
  )
}
