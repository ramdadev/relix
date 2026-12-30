import { keepPreviousData, useQuery } from "@tanstack/react-query"
import {
  BanIcon,
  CircleAlertIcon,
  ClockIcon,
  DownloadIcon,
  FileIcon,
  PauseIcon,
  PlayIcon,
  Trash2Icon,
  UsersIcon,
} from "lucide-react"
import { useState } from "react"
import { useNavigate, useParams } from "react-router"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { Page } from "@/components/page"
import { EmptyState, QueryState } from "@/components/query-state"
import {
  BroadcastStatusBadge,
  RECIPIENT_STATUS,
  RecipientStatusBadge,
} from "@/components/status-badge"
import { SubmitButton } from "@/components/submit-button"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Progress } from "@/components/ui/progress"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { t, translateError } from "@/i18n"
import { devicePath, useDeviceId } from "@/lib/current-device"
import {
  formatDateTime,
  formatNumber,
  formatPhone,
  isGroupJid,
} from "@/lib/format"
import { keys, useAction, useDeviceApi } from "@/lib/queries"
import type { Broadcast, RecipientStatus } from "@/lib/types"

const PAGE_SIZE = 100

/** Receipts still come in after the last message. */
const refreshEvery = (broadcast?: Broadcast) =>
  broadcast?.status === "running" ? 3_000 : 15_000

export default function BroadcastDetailPage() {
  const deviceId = useDeviceId()
  const id = useParams().broadcast!
  const device = useDeviceApi(deviceId)
  const broadcast = useQuery({
    queryKey: keys.device(deviceId, "broadcast", id),
    queryFn: () => device.broadcast(id),
    staleTime: 0,
    refetchInterval: (query) => refreshEvery(query.state.data),
  })
  const { data } = broadcast

  return (
    <Page
      title={data?.name || t("Broadcast")}
      description={
        data && t("Started {time}", { time: formatDateTime(data.created_at) })
      }
      actions={data && <Actions broadcast={data} />}
    >
      <QueryState query={broadcast}>
        {(data) => (
          <>
            <Summary broadcast={data} />
            <div className="grid grid-cols-1 items-start gap-4 xl:grid-cols-3">
              <div className="min-w-0 xl:col-span-2">
                <Recipients broadcast={data} />
              </div>
              <MessageCard broadcast={data} />
            </div>
          </>
        )}
      </QueryState>
    </Page>
  )
}

function Actions({ broadcast: { id, status } }: { broadcast: Broadcast }) {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const navigate = useNavigate()
  const list = keys.device(deviceId, "broadcasts")
  const change = useAction(
    (action: "pause" | "resume" | "cancel") =>
      device.changeBroadcast(id, action),
    { invalidate: [list, keys.device(deviceId, "broadcast", id)] }
  )
  const remove = useAction(() => device.deleteBroadcast(id), {
    success: t("Broadcast deleted"),
    invalidate: [list],
    onSuccess: () => navigate(devicePath(deviceId, "broadcast")),
  })
  const ended = status === "finished" || status === "cancelled"

  return (
    <>
      {status === "running" && (
        <SubmitButton
          type="button"
          variant="outline"
          icon={PauseIcon}
          pending={change.isPending}
          onClick={() => change.mutate("pause")}
        >
          {t("Pause")}
        </SubmitButton>
      )}
      {status === "paused" && (
        <SubmitButton
          type="button"
          icon={PlayIcon}
          pending={change.isPending}
          onClick={() => change.mutate("resume")}
        >
          {t("Resume")}
        </SubmitButton>
      )}
      {!ended && (
        <ConfirmDialog
          trigger={
            <Button variant="outline">
              <BanIcon data-icon="inline-start" />
              {t("Cancel")}
            </Button>
          }
          title={t("Cancel this broadcast?")}
          description={t(
            "Messages that haven't gone out are never sent. The report stays."
          )}
          action={t("Cancel broadcast")}
          onConfirm={() => change.mutateAsync("cancel")}
        />
      )}
      <Button
        variant="outline"
        render={<a href={device.broadcastReportUrl(id)} download />}
        nativeButton={false}
      >
        <DownloadIcon data-icon="inline-start" />
        {t("Download report")}
      </Button>
      {ended && (
        <ConfirmDialog
          trigger={
            <Button variant="outline">
              <Trash2Icon data-icon="inline-start" />
              {t("Delete")}
            </Button>
          }
          title={t("Delete this broadcast?")}
          description={t(
            "This deletes the report. Messages that were sent stay in the chats."
          )}
          action={t("Delete")}
          onConfirm={() => remove.mutateAsync()}
        />
      )}
    </>
  )
}

function waitingText({ waiting, next_at }: Broadcast) {
  const time = next_at ? formatDateTime(next_at) : ""
  switch (waiting) {
    case "offline":
      return t("This number is offline. The broadcast goes on once it's back.")
    case "hours":
      return t("Outside the sending hours. It goes on at {time}.", { time })
    case "daily_limit":
      return t("The daily limit is reached. It goes on at {time}.", { time })
    case "queue":
      return t("Another broadcast of this number goes first.")
    case "error":
      return t("WhatsApp didn't answer. It tries again at {time}.", { time })
  }
}

function Summary({ broadcast }: { broadcast: Broadcast }) {
  const { counts, total, status, problem } = broadcast
  const delivered = counts.delivered + counts.read
  const waiting = status === "running" ? waitingText(broadcast) : undefined
  const figures = [
    { label: t("Sent"), value: counts.sent + delivered },
    { label: t("Delivered"), value: delivered },
    { label: t("Read"), value: counts.read },
    { label: t("Not sent"), value: counts.failed + counts.skipped },
  ]

  return (
    <Card>
      <CardContent className="flex flex-col gap-5">
        <Progress
          value={total - counts.pending}
          max={total}
          aria-label={t("Progress")}
        >
          <BroadcastStatusBadge status={status} />
          <span className="ml-auto text-sm text-muted-foreground tabular-nums">
            {t("{done} of {total}", { done: total - counts.pending, total })}
          </span>
        </Progress>
        {(problem || waiting) && (
          <Alert>
            {problem ? <CircleAlertIcon /> : <ClockIcon />}
            <AlertDescription>
              {problem ? translateError(problem) : waiting}
            </AlertDescription>
          </Alert>
        )}
        <dl className="grid grid-cols-2 gap-4 sm:grid-cols-4">
          {figures.map(({ label, value }) => (
            <div key={label} className="flex flex-col gap-0.5">
              <dt className="text-sm text-muted-foreground">{label}</dt>
              <dd className="text-2xl font-semibold">{formatNumber(value)}</dd>
            </div>
          ))}
        </dl>
      </CardContent>
    </Card>
  )
}

const FILTERS: { value: RecipientStatus | "all"; label: string }[] = [
  { value: "all", label: t("Everyone") },
  ...(Object.keys(RECIPIENT_STATUS) as RecipientStatus[]).map((value) => ({
    value,
    label: RECIPIENT_STATUS[value].label,
  })),
]

function Recipients({ broadcast }: { broadcast: Broadcast }) {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [filter, setFilter] = useState<RecipientStatus | "all">("all")
  const [page, setPage] = useState(0)
  const { id, total, counts } = broadcast
  const matching = filter === "all" ? total : counts[filter]
  const pages = Math.max(Math.ceil(matching / PAGE_SIZE), 1)
  const shown = Math.min(page, pages - 1)
  const results = useQuery({
    queryKey: keys.device(
      deviceId,
      "broadcast",
      id,
      "recipients",
      filter,
      String(shown)
    ),
    queryFn: () =>
      device.broadcastResults(id, filter, PAGE_SIZE, shown * PAGE_SIZE),
    staleTime: 0,
    refetchInterval: refreshEvery(broadcast),
    placeholderData: keepPreviousData,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Recipients")}</CardTitle>
        <CardDescription>
          {t(
            "Read only shows for people who have read receipts turned on. Groups stay at sent."
          )}
        </CardDescription>
        <CardAction>
          <Select
            items={FILTERS}
            value={filter}
            onValueChange={(next) => {
              if (!next) return
              setFilter(next)
              setPage(0)
            }}
          >
            <SelectTrigger aria-label={t("Filter")} size="sm" className="w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {FILTERS.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </CardAction>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        <QueryState query={results}>
          {(rows) =>
            rows.length === 0 ? (
              <EmptyState
                icon={UsersIcon}
                title={t("Nobody here")}
                description={t("No message has this status now.")}
              />
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("Number")}</TableHead>
                    <TableHead>{t("State")}</TableHead>
                    <TableHead className="hidden sm:table-cell">
                      {t("Sent at")}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.map((row) => (
                    <TableRow key={row.position}>
                      <TableCell className="whitespace-normal">
                        <div className="font-medium tabular-nums">
                          {isGroupJid(row.phone)
                            ? t("Group")
                            : formatPhone(row.phone)}
                        </div>
                        {row.values && (
                          <span className="line-clamp-1 text-xs wrap-anywhere text-muted-foreground">
                            {Object.values(row.values)
                              .filter(Boolean)
                              .join(" · ")}
                          </span>
                        )}
                      </TableCell>
                      <TableCell className="whitespace-normal">
                        <RecipientStatusBadge status={row.status} />
                        {row.error && row.status === "failed" && (
                          <div className="mt-1 text-xs wrap-anywhere text-muted-foreground">
                            {translateError(row.error)}
                          </div>
                        )}
                      </TableCell>
                      <TableCell className="hidden tabular-nums sm:table-cell">
                        {row.sent_at && formatDateTime(row.sent_at)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )
          }
        </QueryState>
        {pages > 1 && (
          <div className="flex items-center justify-end gap-2">
            <span className="text-sm text-muted-foreground tabular-nums">
              {t("Page {page} of {pages}", { page: shown + 1, pages })}
            </span>
            <Button
              variant="outline"
              size="sm"
              disabled={shown === 0}
              onClick={() => setPage(shown - 1)}
            >
              {t("Previous")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={shown >= pages - 1}
              onClick={() => setPage(shown + 1)}
            >
              {t("Next")}
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  )
}

function MessageCard({
  broadcast: { message, file_name, settings },
}: {
  broadcast: Broadcast
}) {
  const { min_delay, max_delay, daily_limit, send_from, send_until } = settings
  const facts = [
    t("{min} to {max} seconds between messages", {
      min: min_delay,
      max: max_delay,
    }),
    daily_limit > 0
      ? t("At most {limit} messages a day", { limit: daily_limit })
      : t("No daily limit"),
    send_from
      ? t("From {from} to {until} ({zone})", {
          from: send_from,
          until: send_until,
          zone: settings.time_zone || t("server time"),
        })
      : t("At any time of day"),
  ]
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Message")}</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-4 text-sm">
        {file_name && (
          <p className="flex items-center gap-1.5 font-medium wrap-anywhere">
            <FileIcon className="size-4 shrink-0" />
            {file_name}
          </p>
        )}
        {message && (
          <p className="wrap-anywhere whitespace-pre-wrap">{message}</p>
        )}
        <ul className="flex flex-col gap-1 border-t pt-4 text-muted-foreground">
          {facts.map((fact) => (
            <li key={fact}>{fact}</li>
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}
