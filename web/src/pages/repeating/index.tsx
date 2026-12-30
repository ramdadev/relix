import { useQuery } from "@tanstack/react-query"
import {
  EllipsisVerticalIcon,
  HistoryIcon,
  PauseIcon,
  PencilIcon,
  PlayIcon,
  PlusIcon,
  RepeatIcon,
  SkipForwardIcon,
  Trash2Icon,
} from "lucide-react"
import { useState } from "react"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { EmptyState, QueryState } from "@/components/query-state"
import {
  RepeatingRunBadge,
  RepeatingStatusBadge,
} from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemTitle,
} from "@/components/ui/item"
import { ScrollArea } from "@/components/ui/scroll-area"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { t, translateError } from "@/i18n"
import { useDeviceId } from "@/lib/current-device"
import { formatDateTime, formatPhone, isGroupJid } from "@/lib/format"
import { keys, useAction, useDeviceApi, useGroups } from "@/lib/queries"
import type { Repeating } from "@/lib/types"
import { RepeatingForm } from "./form"
import { describeEnd, describeRule } from "./rule"

export function NewRepeating() {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button onClick={() => setOpen(true)}>
        <PlusIcon data-icon="inline-start" />
        {t("Repeat message")}
      </Button>
      <FormDialog open={open} onOpenChange={setOpen} />
    </>
  )
}

function FormDialog({
  saved,
  open,
  onOpenChange,
}: {
  saved?: Repeating
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>
            {saved ? t("Edit repeating message") : t("Repeat message")}
          </DialogTitle>
          <DialogDescription>
            {t("The server sends the same text each time.")}
          </DialogDescription>
        </DialogHeader>
        <RepeatingForm saved={saved} onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  )
}

export function RepeatingList() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const repeating = useQuery({
    queryKey: keys.device(deviceId, "repeating"),
    queryFn: device.repeating,
    staleTime: 0,
    refetchInterval: 10_000,
  })
  const hasGroups = repeating.data?.some(({ phone }) => isGroupJid(phone))
  const groups = useGroups(deviceId, !!hasGroups)

  return (
    <QueryState query={repeating}>
      {(rows) =>
        rows.length === 0 ? (
          <EmptyState
            icon={RepeatIcon}
            title={t("Nothing repeats yet")}
            description={t(
              "Send the same text every day, on some weekdays or every month, such as a reminder to a group."
            )}
          />
        ) : (
          <Card className="py-0">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("To")}</TableHead>
                  <TableHead className="hidden lg:table-cell">
                    {t("Message")}
                  </TableHead>
                  <TableHead className="hidden lg:table-cell">
                    {t("Next time")}
                  </TableHead>
                  <TableHead>{t("State")}</TableHead>
                  <TableHead className="w-0">
                    <span className="sr-only">{t("Actions")}</span>
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((row) => (
                  <RepeatingRow
                    key={row.id}
                    row={row}
                    name={
                      isGroupJid(row.phone)
                        ? (groups.data?.find(({ JID }) => JID === row.phone)
                            ?.Name ?? t("Group"))
                        : formatPhone(row.phone)
                    }
                  />
                ))}
              </TableBody>
            </Table>
          </Card>
        )
      }
    </QueryState>
  )
}

function NextTime({ row }: { row: Repeating }) {
  if (row.next.length === 0) return "—"
  return formatDateTime(row.next[0])
}

function RepeatingRow({ row, name }: { row: Repeating; name: string }) {
  const end = describeEnd(row, row.sent)
  const problem =
    row.last_run?.status === "failed" || row.last_run?.status === "skipped"
      ? row.last_run
      : undefined
  return (
    <TableRow>
      <TableCell className="whitespace-normal">
        <div className="font-medium wrap-anywhere tabular-nums">{name}</div>
        <div className="text-xs text-muted-foreground">
          {describeRule(row)}
          {end && ` · ${end}`}
        </div>
        {/* Small screens fold the message and time into this cell. */}
        <div className="flex flex-col gap-0.5 lg:hidden">
          <span className="line-clamp-2 wrap-anywhere">{row.message}</span>
          <span className="text-xs text-muted-foreground tabular-nums">
            {t("Next time")}: <NextTime row={row} />
          </span>
        </div>
      </TableCell>
      <TableCell className="hidden whitespace-normal lg:table-cell">
        <span className="line-clamp-2 wrap-anywhere">{row.message}</span>
        {problem && (
          <span className="text-xs text-muted-foreground">
            {formatDateTime(problem.due_at)}:{" "}
            {translateError(problem.error ?? "")}
          </span>
        )}
      </TableCell>
      <TableCell className="hidden tabular-nums lg:table-cell">
        <NextTime row={row} />
      </TableCell>
      <TableCell>
        <RepeatingStatusBadge status={row.status} />
      </TableCell>
      <TableCell>
        <RowActions row={row} />
      </TableCell>
    </TableRow>
  )
}

function RowActions({ row }: { row: Repeating }) {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [dialog, setDialog] = useState<"edit" | "history" | "delete">()
  const list = keys.device(deviceId, "repeating")
  const change = useAction(
    (action: "pause" | "resume" | "skip") =>
      device.changeRepeating(row.id, action),
    {
      invalidate: [list],
      success: ({ next }, action) =>
        action === "pause"
          ? t("Paused")
          : next.length > 0
            ? t("Next time: {time}", { time: formatDateTime(next[0]) })
            : t("Finished"),
    }
  )
  const remove = useAction(() => device.deleteRepeating(row.id), {
    success: t("Repeating message deleted"),
    invalidate: [list],
  })
  const show = (name: typeof dialog) => (open: boolean) =>
    setDialog(open ? name : undefined)

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button variant="ghost" size="icon-sm" aria-label={t("Actions")} />
          }
        >
          <EllipsisVerticalIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-auto min-w-44">
          <DropdownMenuGroup>
            <DropdownMenuItem onClick={() => setDialog("edit")}>
              <PencilIcon />
              {t("Edit")}
            </DropdownMenuItem>
            {row.status === "active" && (
              <>
                <DropdownMenuItem onClick={() => change.mutate("skip")}>
                  <SkipForwardIcon />
                  {t("Skip the next time")}
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => change.mutate("pause")}>
                  <PauseIcon />
                  {t("Pause")}
                </DropdownMenuItem>
              </>
            )}
            {row.status === "paused" && (
              <DropdownMenuItem onClick={() => change.mutate("resume")}>
                <PlayIcon />
                {t("Resume")}
              </DropdownMenuItem>
            )}
            <DropdownMenuItem onClick={() => setDialog("history")}>
              <HistoryIcon />
              {t("What happened")}
            </DropdownMenuItem>
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuGroup>
            <DropdownMenuItem
              variant="destructive"
              onClick={() => setDialog("delete")}
            >
              <Trash2Icon />
              {t("Delete")}
            </DropdownMenuItem>
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <FormDialog
        saved={row}
        open={dialog === "edit"}
        onOpenChange={show("edit")}
      />
      <Dialog open={dialog === "history"} onOpenChange={show("history")}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("What happened")}</DialogTitle>
            <DialogDescription>
              {t("The last 100 times, newest first.")}
            </DialogDescription>
          </DialogHeader>
          <Runs id={row.id} />
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={dialog === "delete"}
        onOpenChange={show("delete")}
        title={t("Delete this repeating message?")}
        description={t("It stops, and its history is deleted too.")}
        action={t("Delete")}
        onConfirm={() => remove.mutateAsync()}
      />
    </>
  )
}

function Runs({ id }: { id: string }) {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const runs = useQuery({
    queryKey: keys.device(deviceId, "repeating-runs", id),
    queryFn: () => device.repeatingRuns(id),
    staleTime: 0,
  })
  return (
    <QueryState query={runs}>
      {(list) =>
        list.length === 0 ? (
          <EmptyState
            icon={HistoryIcon}
            title={t("Nothing yet")}
            description={t("The first time is still to come.")}
          />
        ) : (
          <ScrollArea className="max-h-96">
            <ItemGroup className="has-data-[size=sm]:gap-0">
              {list.map((run) => (
                <Item key={run.due_at} size="sm" className="px-0">
                  <ItemContent>
                    <ItemTitle className="tabular-nums">
                      {formatDateTime(run.due_at)}
                    </ItemTitle>
                    {run.error && (
                      <ItemDescription className="line-clamp-none">
                        {translateError(run.error)}
                      </ItemDescription>
                    )}
                  </ItemContent>
                  <ItemActions>
                    <RepeatingRunBadge status={run.status} />
                  </ItemActions>
                </Item>
              ))}
            </ItemGroup>
          </ScrollArea>
        )
      }
    </QueryState>
  )
}
