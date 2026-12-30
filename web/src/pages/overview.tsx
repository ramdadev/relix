import {
  ActivityIcon,
  ArrowDownLeftIcon,
  ArrowUpRightIcon,
  ClockIcon,
  InboxIcon,
  MegaphoneIcon,
  SendIcon,
  SmartphoneIcon,
  TriangleAlertIcon,
  UsersIcon,
  WebhookIcon,
} from "lucide-react"
import { Link } from "react-router"

import { AddDeviceDialog } from "@/components/add-device-dialog"
import { ContactAvatar } from "@/components/contact-avatar"
import { IconTile } from "@/components/icon-tile"
import { Page } from "@/components/page"
import { EmptyState, QueryState } from "@/components/query-state"
import { DeviceStatusBadge } from "@/components/status-badge"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item"
import { Skeleton } from "@/components/ui/skeleton"
import { t } from "@/i18n"
import { useAllChats } from "@/lib/chats"
import { devicePath, preferredDevice } from "@/lib/current-device"
import {
  deviceName,
  formatNumber,
  formatPhone,
  formatWhen,
  isGroupJid,
} from "@/lib/format"
import { messagePreview } from "@/lib/message-preview"
import { useDevices, useMessagesToday, useMetrics } from "@/lib/queries"
import type { Tone } from "@/lib/tone"
import type { Device } from "@/lib/types"

const RECENT_LIMIT = 8

const QUICK_ACTIONS = [
  { page: "send", label: t("Send a message"), icon: SendIcon },
  { page: "broadcast", label: t("Start a broadcast"), icon: MegaphoneIcon },
  { page: "outbox", label: t("Schedule a message"), icon: ClockIcon },
  { page: "inbox", label: t("Open the inbox"), icon: InboxIcon },
]

export default function OverviewPage() {
  const devices = useDevices()
  const metrics = useMetrics()
  const today = useMessagesToday()
  // Without saved messages, only the counters of the running server are left.
  const messages = today.data?.saved === false ? metrics : today
  const period = today.data?.saved ? t("Today") : t("Since the server started")
  const linked = devices.data?.filter((device) => device.phone)
  const sender = preferredDevice(devices.data ?? [])
  const online = linked?.filter((device) => device.connected).length

  return (
    <Page title={t("Overview")} actions={<AddDeviceDialog />}>
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Stat
          label={t("Numbers online")}
          icon={SmartphoneIcon}
          tone="teal"
          value={
            linked &&
            t("{count} of {total}", {
              count: online ?? 0,
              total: linked.length,
            })
          }
          failed={devices.isError}
        />
        <Stat
          label={t("Messages sent")}
          icon={ArrowUpRightIcon}
          tone="blue"
          value={messages.data && formatNumber(messages.data.sent)}
          period={today.data && period}
          failed={messages.isError}
        />
        <Stat
          label={t("Messages received")}
          icon={ArrowDownLeftIcon}
          tone="violet"
          value={messages.data && formatNumber(messages.data.received)}
          period={today.data && period}
          failed={messages.isError}
        />
        <Stat
          label={t("Webhooks delivered")}
          icon={WebhookIcon}
          tone="orange"
          value={metrics.data && formatNumber(metrics.data.delivered)}
          period={t("Since the server started")}
          note={
            metrics.data?.failed
              ? t("{count} failed", { count: metrics.data.failed })
              : undefined
          }
          failed={metrics.isError}
        />
      </div>

      {sender && <QuickActions device={sender} />}

      <div className="grid items-start gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("Numbers")}</CardTitle>
            <CardDescription>
              {t("WhatsApp accounts linked to this server.")}
            </CardDescription>
            <CardAction>
              <Button
                variant="outline"
                size="sm"
                render={<Link to="/devices" />}
                nativeButton={false}
              >
                {t("Manage")}
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            <QueryState query={devices}>
              {(items) =>
                items.length === 0 ? (
                  <EmptyState
                    icon={SmartphoneIcon}
                    title={t("No numbers yet")}
                    description={t(
                      "Link a WhatsApp account to start sending messages."
                    )}
                  />
                ) : (
                  <ItemGroup className="has-data-[size=sm]:gap-1">
                    {items.map((device) => (
                      <Item
                        key={device.id}
                        size="sm"
                        render={
                          <Link
                            to={
                              device.phone ? devicePath(device.id) : "/devices"
                            }
                          />
                        }
                      >
                        <ItemMedia>
                          <ContactAvatar
                            jid={device.id}
                            name={deviceName(device)}
                            icon={device.phone ? undefined : SmartphoneIcon}
                          />
                        </ItemMedia>
                        <ItemContent>
                          <ItemTitle className="tabular-nums">
                            {deviceName(device)}
                          </ItemTitle>
                          {device.label && device.phone && (
                            <ItemDescription className="tabular-nums">
                              {formatPhone(device.phone)}
                            </ItemDescription>
                          )}
                        </ItemContent>
                        <ItemActions>
                          <DeviceStatusBadge device={device} />
                        </ItemActions>
                      </Item>
                    ))}
                  </ItemGroup>
                )
              }
            </QueryState>
          </CardContent>
        </Card>

        <RecentMessages devices={devices.data ?? []} />
      </div>
    </Page>
  )
}

function Stat({
  label,
  icon,
  tone,
  value,
  period,
  note,
  failed,
}: {
  label: string
  icon: React.ComponentType<{ className?: string }>
  tone: Tone
  value?: string
  /** What the value counts. */
  period?: string
  note?: string
  failed: boolean
}) {
  return (
    <Card size="sm">
      <CardHeader>
        <CardDescription>{label}</CardDescription>
        <CardAction>
          <IconTile icon={icon} tone={tone} />
        </CardAction>
      </CardHeader>
      <CardContent className="flex flex-wrap items-center gap-x-2 gap-y-1">
        {value === undefined && !failed ? (
          <Skeleton className="h-9 w-16" />
        ) : (
          <span className="font-heading text-3xl font-semibold">
            {value ?? "—"}
          </span>
        )}
        {note && (
          <Badge variant="destructive">
            <TriangleAlertIcon data-icon="inline-start" />
            {note}
          </Badge>
        )}
        {period && (
          <span className="w-full text-xs text-muted-foreground">{period}</span>
        )}
      </CardContent>
    </Card>
  )
}

function QuickActions({ device }: { device: Device }) {
  return (
    <Card size="sm">
      <CardHeader>
        <CardTitle>{t("Quick actions")}</CardTitle>
        <CardDescription className="tabular-nums">
          {t("Using {name}", { name: deviceName(device) })}
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
        {QUICK_ACTIONS.map(({ page, label, icon }) => (
          <Item
            key={page}
            size="xs"
            variant="outline"
            render={<Link to={devicePath(device.id, page)} />}
          >
            <ItemMedia>
              <IconTile icon={icon} />
            </ItemMedia>
            <ItemContent>
              <ItemTitle>{label}</ItemTitle>
            </ItemContent>
          </Item>
        ))}
      </CardContent>
    </Card>
  )
}

function RecentMessages({ devices }: { devices: Device[] }) {
  const { chats, isPending } = useAllChats(devices.map(({ id }) => id))
  const recent = chats.slice(0, RECENT_LIMIT)

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Recent messages")}</CardTitle>
        <CardDescription>
          {t("The latest message of each chat, from all your numbers.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isPending && recent.length === 0 ? (
          <div className="flex flex-col gap-3" aria-busy="true">
            <Skeleton className="h-12 w-full" />
            <Skeleton className="h-12 w-full" />
          </div>
        ) : recent.length === 0 ? (
          <EmptyState
            icon={ActivityIcon}
            title={t("Nothing yet")}
            description={t("New messages show up here as they arrive.")}
          />
        ) : (
          <ItemGroup className="has-data-[size=sm]:gap-1">
            {recent.map(({ deviceId, chat, name, last_message: message }) => {
              const title =
                name || (isGroupJid(chat) ? t("Group") : formatPhone(chat))
              return (
                <Item
                  key={`${deviceId}-${chat}`}
                  size="sm"
                  render={
                    <Link
                      to={devicePath(
                        deviceId,
                        `inbox/${encodeURIComponent(chat)}`
                      )}
                    />
                  }
                >
                  <ItemMedia>
                    <ContactAvatar
                      jid={chat}
                      name={title}
                      icon={isGroupJid(chat) ? UsersIcon : undefined}
                    />
                  </ItemMedia>
                  <ItemContent className="min-w-0">
                    <ItemTitle className="max-w-full">
                      <span className="truncate">{title}</span>
                    </ItemTitle>
                    <ItemDescription className="truncate">
                      {isGroupJid(chat) &&
                        message.sender_name &&
                        `${message.sender_name}: `}
                      {messagePreview(message)}
                    </ItemDescription>
                  </ItemContent>
                  <ItemActions className="text-xs text-muted-foreground tabular-nums">
                    {message.from_me ? (
                      <ArrowUpRightIcon
                        className="size-4"
                        aria-label={t("Sent")}
                      />
                    ) : (
                      <ArrowDownLeftIcon
                        className="size-4"
                        aria-label={t("Received")}
                      />
                    )}
                    {formatWhen(message.time)}
                  </ItemActions>
                </Item>
              )
            })}
          </ItemGroup>
        )}
      </CardContent>
    </Card>
  )
}
