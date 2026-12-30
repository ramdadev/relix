import { useQuery } from "@tanstack/react-query"
import { MegaphoneIcon, PlusIcon } from "lucide-react"
import { Link } from "react-router"

import { Page } from "@/components/page"
import { EmptyState, QueryState } from "@/components/query-state"
import { BroadcastStatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import { Progress } from "@/components/ui/progress"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { t } from "@/i18n"
import { devicePath, useDeviceId } from "@/lib/current-device"
import { formatDateTime } from "@/lib/format"
import { keys, useDeviceApi } from "@/lib/queries"

export default function BroadcastPage() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const broadcasts = useQuery({
    queryKey: keys.device(deviceId, "broadcasts"),
    queryFn: device.broadcasts,
    staleTime: 0,
    refetchInterval: 5_000,
  })
  const create = (
    <Button
      render={<Link to={devicePath(deviceId, "broadcast/new")} />}
      nativeButton={false}
    >
      <PlusIcon data-icon="inline-start" />
      {t("New broadcast")}
    </Button>
  )

  return (
    <Page
      title={t("Broadcast")}
      description={t(
        "Send a personal message to many people, one after another."
      )}
      actions={create}
    >
      <QueryState query={broadcasts}>
        {(rows) =>
          rows.length === 0 ? (
            <EmptyState
              icon={MegaphoneIcon}
              title={t("No broadcast yet")}
              description={t(
                "Write one text, take the recipients from a list or a CSV file, and see who got it and who read it."
              )}
            />
          ) : (
            <Card className="py-0">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("Broadcast")}</TableHead>
                    <TableHead>{t("State")}</TableHead>
                    <TableHead className="w-1/4">{t("Progress")}</TableHead>
                    <TableHead className="hidden lg:table-cell">
                      {t("Started")}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.map((row) => {
                    const done = row.total - row.counts.pending
                    return (
                      <TableRow key={row.id}>
                        <TableCell className="whitespace-normal">
                          <Link
                            to={devicePath(deviceId, `broadcast/${row.id}`)}
                            className="line-clamp-1 font-medium wrap-anywhere hover:underline"
                          >
                            {row.name || row.message || row.file_name}
                          </Link>
                          {row.name && (
                            <span className="line-clamp-1 text-xs wrap-anywhere text-muted-foreground">
                              {row.message || row.file_name}
                            </span>
                          )}
                        </TableCell>
                        <TableCell>
                          <BroadcastStatusBadge status={row.status} />
                        </TableCell>
                        <TableCell>
                          <Progress
                            value={done}
                            max={row.total}
                            aria-label={t("Progress")}
                            className="gap-1"
                          >
                            <span className="text-xs text-muted-foreground tabular-nums">
                              {t("{done} of {total}", {
                                done,
                                total: row.total,
                              })}
                            </span>
                          </Progress>
                        </TableCell>
                        <TableCell className="hidden tabular-nums lg:table-cell">
                          {formatDateTime(row.created_at)}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            </Card>
          )
        }
      </QueryState>
    </Page>
  )
}
