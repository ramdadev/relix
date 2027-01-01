import { useQuery } from "@tanstack/react-query"

import { ChatAvatar } from "@/components/chat-avatar"
import { QueryState } from "@/components/query-state"
import {
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { ScrollArea } from "@/components/ui/scroll-area"
import { t } from "@/i18n"
import {
  formatDateTime,
  formatPhone,
  formatTime,
  isGroupJid,
  jidUser,
} from "@/lib/format"
import { messagePreview } from "@/lib/message-preview"
import { keys, useDeviceApi } from "@/lib/queries"
import type { ChatMessage, MessageInfo, PersonReceipt } from "@/lib/types"
import { MessageStatus } from "@/pages/inbox/message-status"

const REFRESH_MS = 5000

type Status = PersonReceipt["status"]

/** When a message from this number was sent, delivered and read; in a group for every member. */
export function MessageInfoPanel({
  deviceId,
  message,
}: {
  deviceId: string
  message: ChatMessage
}) {
  const device = useDeviceApi(deviceId)
  const info = useQuery({
    queryKey: keys.device(deviceId, "message-info", message.id),
    queryFn: () => device.messageInfo(message.id),
    staleTime: 0,
    refetchInterval: REFRESH_MS,
  })

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t("Message info")}</DialogTitle>
        <DialogDescription className="line-clamp-2 wrap-anywhere">
          {messagePreview(message)}
        </DialogDescription>
      </DialogHeader>
      <QueryState query={info}>
        {(data) =>
          isGroupJid(data.chat) ? (
            <GroupInfo deviceId={deviceId} info={data} />
          ) : (
            <PrivateInfo deviceId={deviceId} info={data} />
          )
        }
      </QueryState>
    </>
  )
}

function Step({
  status,
  label,
  children,
}: {
  status: Status
  label: string
  children: React.ReactNode
}) {
  return (
    <div className="flex items-center gap-3 py-2.5">
      <MessageStatus status={status} />
      <dt className="flex-1">{label}</dt>
      <dd className="text-muted-foreground tabular-nums">{children}</dd>
    </div>
  )
}

function PrivateInfo({
  deviceId,
  info,
}: {
  deviceId: string
  info: MessageInfo
}) {
  const receipt = info.receipts[0]
  const when = (time: string | undefined, reached: boolean) =>
    time ? formatDateTime(time) : reached ? t("Time unknown") : t("Not yet")

  return (
    <dl className="divide-y">
      {/* Nobody else receives what you write to yourself. */}
      {receipt && jidUser(info.chat) !== deviceId && (
        <>
          <Step status="read" label={t("Read")}>
            {when(receipt.read_at, receipt.status === "read")}
          </Step>
          <Step status="delivered" label={t("Delivered")}>
            {when(receipt.delivered_at, receipt.status !== "sent")}
          </Step>
        </>
      )}
      <Step status="sent" label={t("Sent")}>
        {formatDateTime(info.time)}
      </Step>
    </dl>
  )
}

const SECTIONS = [
  { status: "read", label: "Read by {count}" },
  { status: "delivered", label: "Delivered to {count}" },
  { status: "sent", label: "Not received by {count} yet" },
] as const

function GroupInfo({
  deviceId,
  info,
}: {
  deviceId: string
  info: MessageInfo
}) {
  return (
    // Long names are cut off instead of making this wider than the dialog.
    <div className="flex min-w-0 flex-col gap-4">
      <dl className="border-b">
        <Step status="sent" label={t("Sent")}>
          {formatDateTime(info.time)}
        </Step>
      </dl>
      {info.receipts.length === 0 && (
        <p className="text-muted-foreground">
          {t("Relix doesn't know who received this message.")}
        </p>
      )}
      <ScrollArea className="flex max-h-[60vh] flex-col">
        <div className="flex flex-col gap-4 pr-3">
          {SECTIONS.map(({ status, label }) => {
            const people = info.receipts.filter(
              (person) => person.status === status
            )
            if (people.length === 0) return null
            return (
              <section key={status} className="flex flex-col gap-2">
                <h3 className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
                  {status !== "sent" && <MessageStatus status={status} />}
                  {t(label, { count: people.length })}
                </h3>
                <ul className="flex flex-col gap-2.5">
                  {people.map((person) => (
                    <Person
                      key={person.jid}
                      deviceId={deviceId}
                      sent={info.time}
                      person={person}
                    />
                  ))}
                </ul>
              </section>
            )
          })}
        </div>
      </ScrollArea>
    </div>
  )
}

/** Leaves out the date when that is the day the message was sent. */
const formatSince = (time: string, sent: string) =>
  new Date(time).toDateString() === new Date(sent).toDateString()
    ? formatTime(time)
    : formatDateTime(time)

function Person({
  deviceId,
  sent,
  person: { jid, name, status, delivered_at, read_at },
}: {
  deviceId: string
  /** When the message was sent. */
  sent: string
  person: PersonReceipt
}) {
  const time = status === "read" ? read_at : delivered_at
  return (
    <li className="flex items-center gap-3">
      <ChatAvatar deviceId={deviceId} chat={jid} size="sm" />
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="truncate">{name || formatPhone(jid)}</span>
        {name && (
          <span className="truncate text-xs text-muted-foreground">
            {formatPhone(jid)}
          </span>
        )}
      </div>
      {status !== "sent" && (
        <div className="flex shrink-0 flex-col items-end text-xs text-muted-foreground tabular-nums">
          <span>{time ? formatSince(time, sent) : t("Time unknown")}</span>
          {status === "read" && delivered_at && (
            <span>
              {t("Delivered {time}", { time: formatSince(delivered_at, sent) })}
            </span>
          )}
        </div>
      )}
    </li>
  )
}
