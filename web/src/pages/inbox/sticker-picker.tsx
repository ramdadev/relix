import { useQuery } from "@tanstack/react-query"
import { StickerIcon } from "lucide-react"
import { useState } from "react"

import { QueryState } from "@/components/query-state"
import { Button } from "@/components/ui/button"
import { InputGroupButton } from "@/components/ui/input-group"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { ScrollArea } from "@/components/ui/scroll-area"
import { Spinner } from "@/components/ui/spinner"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { t } from "@/i18n"
import { deviceApi } from "@/lib/api"
import { threadKey } from "@/lib/chats"
import { setDraftReply, useDraft } from "@/lib/drafts"
import { keys, useAction, useDeviceApi } from "@/lib/queries"

type Props = { deviceId: string; chat: string }

const TABS = [
  {
    value: "favorites",
    label: t("Favorites"),
    empty: t(
      "No favorite stickers yet. Add one to your favorites on the phone, and it shows up here."
    ),
  },
  {
    value: "recent",
    label: t("Recently used"),
    empty: t("No stickers used yet. The ones you send show up here."),
  },
] as const

/** A button that shows the stickers of the phone. A click on one sends it. */
export function StickerPicker({
  anchor,
  deviceId,
  chat,
}: Props & {
  /** What it opens above, so the message being written stays in view. */
  anchor: React.RefObject<HTMLElement | null>
}) {
  const [open, setOpen] = useState(false)
  const { replyTo } = useDraft(deviceId, chat)
  const send = useAction(
    (id: string) => deviceApi(deviceId, replyTo).sendSticker(chat, id),
    {
      invalidate: [
        threadKey(deviceId, chat),
        keys.device(deviceId, "stickers"),
      ],
    }
  )

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <InputGroupButton
            size="icon-sm"
            aria-label={t("Stickers")}
            title={t("Stickers")}
          />
        }
      >
        {send.isPending ? <Spinner /> : <StickerIcon />}
      </PopoverTrigger>
      <PopoverContent
        anchor={anchor}
        side="top"
        align="start"
        className="w-84 max-w-[calc(100vw-1rem)] gap-2 p-2"
      >
        <StickerPanel
          deviceId={deviceId}
          onPick={(id) => {
            setOpen(false)
            send.mutate(id)
            setDraftReply(deviceId, chat)
          }}
        />
      </PopoverContent>
    </Popover>
  )
}

function StickerPanel({
  deviceId,
  onPick,
}: {
  deviceId: string
  onPick: (id: string) => void
}) {
  const device = useDeviceApi(deviceId)
  const stickers = useQuery({
    queryKey: keys.device(deviceId, "stickers"),
    queryFn: device.stickers,
    staleTime: 0,
    refetchInterval: ({ state }) => (state.data?.loading ? 1500 : false),
  })

  return (
    <QueryState query={stickers} rows={4}>
      {(data) => (
        <Tabs defaultValue="favorites">
          <TabsList className="w-full">
            {TABS.map(({ value, label }) => (
              <TabsTrigger key={value} value={value}>
                {label}
              </TabsTrigger>
            ))}
          </TabsList>
          {TABS.map(({ value, empty }) => (
            <TabsContent key={value} value={value}>
              <ScrollArea className="h-72">
                {data[value].length > 0 ? (
                  <div className="grid grid-cols-4 gap-1 pr-2.5">
                    {data[value].map((id, index) => (
                      <Button
                        key={id}
                        type="button"
                        variant="ghost"
                        aria-label={t("Send sticker {number}", {
                          number: index + 1,
                        })}
                        className="aspect-square h-auto w-full p-1"
                        onClick={() => onPick(id)}
                      >
                        <img
                          src={device.stickerUrl(id)}
                          alt=""
                          loading="lazy"
                          className="size-full object-contain"
                        />
                      </Button>
                    ))}
                  </div>
                ) : (
                  !data.loading && (
                    <p className="p-6 text-center text-muted-foreground">
                      {empty}
                    </p>
                  )
                )}
                {data.loading && (
                  <p className="flex items-center justify-center gap-2 p-4 text-muted-foreground">
                    <Spinner />
                    {t("Loading the stickers of your phone…")}
                  </p>
                )}
              </ScrollArea>
            </TabsContent>
          ))}
        </Tabs>
      )}
    </QueryState>
  )
}
