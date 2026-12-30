import { useQuery } from "@tanstack/react-query"
import {
  CircleDashedIcon,
  ImageOffIcon,
  PlayIcon,
  Trash2Icon,
} from "lucide-react"
import { useEffect, useState } from "react"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { MediaPlayer } from "@/components/media-player"
import { EmptyState, QueryState } from "@/components/query-state"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Spinner } from "@/components/ui/spinner"
import { t } from "@/i18n"
import { formatWhen } from "@/lib/format"
import { TYPE_LABEL } from "@/lib/message-preview"
import { keys, useAction, useDeviceApi } from "@/lib/queries"
import { refreshStatuses, useStatuses } from "@/lib/statuses"
import type { StatusUpdate } from "@/lib/types"

function timeLeft(expiresAt: string, now: number) {
  const minutes = Math.max(
    Math.ceil((new Date(expiresAt).getTime() - now) / 60_000),
    1
  )
  return minutes < 60
    ? t("{count} minutes left", { count: minutes })
    : t("{count} hours left", { count: Math.floor(minutes / 60) })
}

export function StatusList({ deviceId }: { deviceId: string }) {
  const statuses = useStatuses(deviceId)
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Your statuses")}</CardTitle>
        <CardDescription>
          {t("What people can see now, also if you posted it on the phone.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <QueryState query={statuses}>
          {(items) =>
            items.length === 0 ? (
              <EmptyState
                icon={CircleDashedIcon}
                title={t("No status right now")}
                description={t(
                  "Post one below. It shows here until it disappears after 24 hours."
                )}
              />
            ) : (
              <ul className="grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-3">
                {items.map((status) => (
                  <li key={status.id} className="min-w-0">
                    <StatusTile
                      deviceId={deviceId}
                      status={status}
                      left={timeLeft(status.expires_at, statuses.dataUpdatedAt)}
                    />
                  </li>
                ))}
              </ul>
            )
          }
        </QueryState>
      </CardContent>
    </Card>
  )
}

function StatusTile({
  deviceId,
  status,
  left,
}: {
  deviceId: string
  status: StatusUpdate
  left: string
}) {
  const device = useDeviceApi(deviceId)
  const remove = useAction(() => device.deleteStatus(status.id), {
    success: t("Status deleted"),
    onSuccess: () => refreshStatuses(deviceId),
  })

  return (
    <article className="flex h-full flex-col overflow-hidden rounded-md border">
      {status.type === "text" ? (
        <div
          className="flex h-52 overflow-y-auto bg-[#334155] p-3 text-white"
          style={{ backgroundColor: background(status) }}
        >
          <p className="m-auto max-w-full text-center text-sm font-medium wrap-anywhere whitespace-pre-wrap">
            {status.text}
          </p>
        </div>
      ) : (
        <StatusMedia deviceId={deviceId} status={status} />
      )}
      {status.type !== "text" && status.text && (
        <p
          className="line-clamp-2 px-3 pt-2 text-sm wrap-anywhere"
          title={status.text}
        >
          {status.text}
        </p>
      )}
      <div className="mt-auto flex items-center justify-between gap-1 py-1.5 pr-1 pl-3">
        <div className="min-w-0 text-xs">
          <p>{formatWhen(status.time)}</p>
          <p className="text-muted-foreground">{left}</p>
        </div>
        <ConfirmDialog
          trigger={
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t("Delete status")}
              title={t("Delete status")}
            >
              <Trash2Icon />
            </Button>
          }
          title={t("Delete this status?")}
          description={t("It disappears from WhatsApp for everyone.")}
          action={t("Delete status")}
          onConfirm={() => remove.mutateAsync()}
        />
      </div>
    </article>
  )
}

/** ARGB as a CSS color. Statuses without one keep the gray of the class. */
const background = ({ background_color: argb }: StatusUpdate) =>
  argb ? `#${(argb & 0xffffff).toString(16).padStart(6, "0")}` : undefined

function StatusMedia({
  deviceId,
  status,
}: {
  deviceId: string
  status: StatusUpdate
}) {
  const device = useDeviceApi(deviceId)
  const file = useQuery({
    queryKey: keys.device(deviceId, "status-file", status.id),
    queryFn: () => device.downloadMedia(status.id),
    staleTime: Infinity,
    retry: false,
  })

  return (
    <div className="grid h-52 place-items-center overflow-hidden bg-muted">
      {file.data ? (
        <BlobView blob={file.data} status={status} />
      ) : file.isError ? (
        <div className="flex flex-col items-center gap-2 p-3 text-center text-xs text-muted-foreground">
          <ImageOffIcon className="size-5" />
          {t("Couldn't load this")}
          <Button variant="outline" size="xs" onClick={() => file.refetch()}>
            {t("Retry")}
          </Button>
        </div>
      ) : (
        <Spinner />
      )}
    </div>
  )
}

/** A cropped preview that opens the whole photo or video. */
function BlobView({ blob, status }: { blob: Blob; status: StatusUpdate }) {
  const [url, setUrl] = useState<string>()
  useEffect(() => {
    const next = URL.createObjectURL(blob)
    // eslint-disable-next-line react-hooks/set-state-in-effect -- the URL has to be revoked by the same effect
    setUrl(next)
    return () => URL.revokeObjectURL(next)
  }, [blob])

  if (!url) return null
  const isImage = status.type === "image"
  const title = isImage ? t("Photo") : TYPE_LABEL[status.type]
  return (
    <Dialog>
      <DialogTrigger
        render={
          <Button
            variant="ghost"
            className="relative size-full rounded-none p-0"
            style={{ backgroundColor: background(status) }}
            aria-label={t("Open {name}", { name: title.toLowerCase() })}
          />
        }
      >
        {isImage && (
          <img
            src={url}
            alt={status.text ?? ""}
            className="size-full object-cover"
          />
        )}
        {status.type === "video" && (
          <video
            src={url}
            muted
            preload="metadata"
            className="size-full object-cover"
          />
        )}
        {!isImage && (
          <span className="absolute inset-0 m-auto grid size-10 place-items-center rounded-full bg-black/60 text-white">
            <PlayIcon className="size-5" />
          </span>
        )}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {status.text && (
            <DialogDescription className="wrap-anywhere whitespace-pre-wrap">
              {status.text}
            </DialogDescription>
          )}
        </DialogHeader>
        <div className="flex justify-center">
          {isImage ? (
            <img
              src={url}
              alt={status.text ?? ""}
              className="max-h-[70vh] rounded-md object-contain"
            />
          ) : (
            <MediaPlayer
              kind={status.type === "audio" ? "audio" : "video"}
              src={url}
            />
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
