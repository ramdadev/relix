import { useQuery } from "@tanstack/react-query"
import { CalendarClockIcon, ListOrderedIcon, PlusIcon } from "lucide-react"
import { useId, useState } from "react"
import { useSearchParams } from "react-router"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { DateTimeField } from "@/components/date-time-field"
import { Page } from "@/components/page"
import { EmptyState, QueryState } from "@/components/query-state"
import { RecipientField } from "@/components/recipient-field"
import { OutboxStatusBadge } from "@/components/status-badge"
import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Textarea } from "@/components/ui/textarea"
import { api } from "@/lib/api"
import { useDeviceId } from "@/lib/current-device"
import {
  formatDateTime,
  formatPhone,
  isGroupJid,
  normalizeRecipient,
  recipientError,
} from "@/lib/format"
import { keys, useAction, useDeviceApi } from "@/lib/queries"
import type { OutboxStatus } from "@/lib/types"

type OutboxRow = {
  id: string
  phone: string
  message: string
  status: OutboxStatus
  when: string
  note?: string
}

const REFRESH_INTERVAL = 10_000

export default function OutboxPage() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [params, setParams] = useSearchParams()
  const tab = params.get("tab") === "queue" ? "queue" : "scheduled"

  const scheduledKey = keys.device(deviceId, "scheduled")
  const scheduled = useQuery({
    queryKey: scheduledKey,
    queryFn: device.scheduled,
    enabled: tab === "scheduled",
    staleTime: 0,
    refetchInterval: REFRESH_INTERVAL,
    select: (items): OutboxRow[] =>
      items
        .toSorted(
          (a, b) => Date.parse(b.scheduled_at) - Date.parse(a.scheduled_at)
        )
        .map((item) => ({ ...item, when: item.scheduled_at })),
  })

  const queueKey = keys.device(deviceId, "queue")
  const queued = useQuery({
    queryKey: queueKey,
    queryFn: device.queued,
    enabled: tab === "queue",
    staleTime: 0,
    refetchInterval: REFRESH_INTERVAL,
    select: (items): OutboxRow[] =>
      items
        .toSorted((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))
        .map((item) => ({
          ...item,
          when: item.created_at,
          note:
            item.status === "pending" && item.retry_count > 0
              ? `Tried ${item.retry_count} of ${item.max_retries} times. Next try ${formatDateTime(item.next_retry)}. ${item.error ?? ""}`
              : item.status === "failed"
                ? item.error
                : undefined,
        })),
  })

  const cancelScheduled = useAction(api.cancelScheduled, {
    success: "Scheduled message cancelled",
    invalidate: [scheduledKey],
  })
  const cancelQueued = useAction(api.cancelQueued, {
    success: "Queued message cancelled",
    invalidate: [queueKey],
  })

  return (
    <Page
      title="Scheduled & queue"
      description="Schedule a text for later, or queue one that keeps retrying until this number is online."
      actions={
        tab === "scheduled" ? (
          <ComposeDialog key="scheduled" mode="schedule" />
        ) : (
          <ComposeDialog key="queue" mode="queue" />
        )
      }
    >
      <Tabs
        value={tab}
        onValueChange={(value) => setParams({ tab: value }, { replace: true })}
        className="gap-4"
      >
        <TabsList>
          <TabsTrigger value="scheduled">Scheduled</TabsTrigger>
          <TabsTrigger value="queue">Queue</TabsTrigger>
        </TabsList>
        <TabsContent value="scheduled">
          <QueryState query={scheduled}>
            {(rows) =>
              rows.length === 0 ? (
                <EmptyState
                  icon={CalendarClockIcon}
                  title="Nothing scheduled"
                  description="Scheduled messages stay here after they're sent."
                />
              ) : (
                <OutboxTable
                  rows={rows}
                  whenLabel="Send at"
                  onCancel={(id) => cancelScheduled.mutateAsync(id)}
                />
              )
            }
          </QueryState>
        </TabsContent>
        <TabsContent value="queue">
          <QueryState query={queued}>
            {(rows) =>
              rows.length === 0 ? (
                <EmptyState
                  icon={ListOrderedIcon}
                  title="The queue is empty"
                  description="Queued messages are retried up to 5 times."
                />
              ) : (
                <OutboxTable
                  rows={rows}
                  whenLabel="Added"
                  onCancel={(id) => cancelQueued.mutateAsync(id)}
                />
              )
            }
          </QueryState>
        </TabsContent>
      </Tabs>
    </Page>
  )
}

function OutboxTable({
  rows,
  whenLabel,
  onCancel,
}: {
  rows: OutboxRow[]
  whenLabel: string
  onCancel: (id: string) => Promise<unknown>
}) {
  return (
    <Card className="py-0">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>To</TableHead>
            <TableHead className="hidden lg:table-cell">Message</TableHead>
            <TableHead className="hidden lg:table-cell">{whenLabel}</TableHead>
            <TableHead>State</TableHead>
            <TableHead className="w-0">
              <span className="sr-only">Actions</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => (
            <TableRow key={row.id}>
              <TableCell className="whitespace-normal">
                <div className="font-medium tabular-nums">
                  {isGroupJid(row.phone) ? "Group" : formatPhone(row.phone)}
                </div>
                {/* Small screens fold the message and time into this cell. */}
                <div className="flex flex-col gap-0.5 lg:hidden">
                  <OutboxMessage row={row} />
                  <span className="text-xs text-muted-foreground tabular-nums">
                    {whenLabel} {formatDateTime(row.when)}
                  </span>
                </div>
              </TableCell>
              <TableCell className="hidden whitespace-normal lg:table-cell">
                <OutboxMessage row={row} />
              </TableCell>
              <TableCell className="hidden tabular-nums lg:table-cell">
                {formatDateTime(row.when)}
              </TableCell>
              <TableCell>
                <OutboxStatusBadge status={row.status} />
              </TableCell>
              <TableCell>
                {row.status === "pending" && (
                  <ConfirmDialog
                    trigger={
                      <Button variant="ghost" size="sm">
                        Cancel
                      </Button>
                    }
                    title="Cancel this message?"
                    description="It won't be sent."
                    action="Cancel message"
                    onConfirm={() => onCancel(row.id)}
                  />
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Card>
  )
}

function OutboxMessage({ row }: { row: OutboxRow }) {
  return (
    <>
      <span className="line-clamp-2 wrap-anywhere">{row.message}</span>
      {row.note && (
        <span className="text-xs text-muted-foreground">{row.note}</span>
      )}
    </>
  )
}

const COMPOSE = {
  schedule: {
    button: "Schedule message",
    description: "The server sends it at the time you pick.",
    success: "Message scheduled",
    list: "scheduled",
  },
  queue: {
    button: "Queue message",
    description:
      "Sent within about 10 seconds, or as soon as this number is back online.",
    success: "Message queued",
    list: "queue",
  },
}

function inOneHour() {
  const time = new Date(Date.now() + 60 * 60_000)
  time.setSeconds(0, 0)
  return time
}

function ComposeDialog({ mode }: { mode: keyof typeof COMPOSE }) {
  const copy = COMPOSE[mode]
  const [open, setOpen] = useState(false)

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button />}>
        <PlusIcon data-icon="inline-start" />
        {copy.button}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{copy.button}</DialogTitle>
          <DialogDescription>{copy.description}</DialogDescription>
        </DialogHeader>
        <ComposeForm mode={mode} onDone={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  )
}

function ComposeForm({
  mode,
  onDone,
}: {
  mode: keyof typeof COMPOSE
  onDone: () => void
}) {
  const id = useId()
  const copy = COMPOSE[mode]
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [to, setTo] = useState("")
  const [message, setMessage] = useState("")
  const [when, setWhen] = useState(inOneHour)
  const [timeError, setTimeError] = useState<string>()

  const create = useAction(
    async () => {
      const body = {
        phone: normalizeRecipient(to),
        message: message.trim(),
      }
      if (mode === "queue") {
        await device.enqueue(body)
      } else {
        await device.schedule({
          ...body,
          scheduled_at: when.toISOString(),
        })
      }
    },
    {
      success: copy.success,
      invalidate: [keys.device(deviceId, copy.list)],
      onSuccess: onDone,
    }
  )

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        if (mode === "schedule" && when.getTime() <= Date.now()) {
          setTimeError("Pick a time in the future.")
          return
        }
        create.mutate()
      }}
    >
      <FieldGroup>
        <RecipientField value={to} onChange={setTo} />
        <Field>
          <FieldLabel htmlFor={`${id}-message`}>Message</FieldLabel>
          <Textarea
            id={`${id}-message`}
            className="max-h-60"
            value={message}
            onChange={(event) => setMessage(event.target.value)}
            required
          />
        </Field>
        {mode === "schedule" && (
          <DateTimeField
            label="Send at"
            value={when}
            error={timeError}
            onChange={(next) => {
              setWhen(next)
              setTimeError(undefined)
            }}
          />
        )}
        <SubmitButton
          pending={create.isPending}
          disabled={!!recipientError(to) || !message.trim()}
        >
          {copy.button}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
