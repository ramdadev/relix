import {
  CalendarPlusIcon,
  EllipsisIcon,
  InboxIcon,
  RefreshCwIcon,
  SendIcon,
  SettingsIcon,
  SmartphoneIcon,
  TagIcon,
  Trash2Icon,
  WebhookIcon,
} from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { AddDeviceDialog } from "@/components/add-device-dialog"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { DeviceAvatar } from "@/components/device-avatar"
import { DeviceLabelForm } from "@/components/device-label-form"
import { DeviceWebhookForm } from "@/components/device-webhook-form"
import { Page } from "@/components/page"
import { EmptyState, QueryState } from "@/components/query-state"
import { DeviceStatusBadge } from "@/components/status-badge"
import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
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
import { t } from "@/i18n"
import { api, deviceApi } from "@/lib/api"
import { devicePath } from "@/lib/current-device"
import { deviceName, formatDateTime, formatPhone } from "@/lib/format"
import { keys, useAction, useDevices } from "@/lib/queries"
import type { Device } from "@/lib/types"

export default function DevicesPage() {
  const devices = useDevices()

  return (
    <Page
      title={t("Devices")}
      description={t(
        "Each number is a WhatsApp account linked to this server."
      )}
      actions={<AddDeviceDialog />}
    >
      <QueryState query={devices}>
        {(items) =>
          items.length === 0 ? (
            <EmptyState
              icon={SmartphoneIcon}
              title={t("No numbers yet")}
              description={t(
                "Link a WhatsApp account with a QR code or a pairing code."
              )}
            />
          ) : (
            <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,21rem),1fr))] gap-4">
              {items.map((device) => (
                <DeviceCard key={device.id} device={device} />
              ))}
            </div>
          )
        }
      </QueryState>
    </Page>
  )
}

function DeviceCard({ device }: { device: Device }) {
  const name = deviceName(device)
  const [confirming, setConfirming] = useState(false)
  const [renaming, setRenaming] = useState(false)
  const [editingWebhook, setEditingWebhook] = useState(false)
  const reconnect = useAction(deviceApi(device.id).reconnect, {
    success: t("Reconnecting"),
    invalidate: [keys.devices],
  })
  const remove = useAction(() => api.removeDevice(device.id), {
    success: t("Number removed"),
    invalidate: [keys.devices],
  })

  return (
    <Card className="pb-0">
      <CardHeader>
        <div className="flex min-w-0 items-center gap-3">
          <DeviceAvatar size="lg" device={device} />
          <div className="min-w-0 tabular-nums">
            <CardTitle className="wrap-anywhere">{name}</CardTitle>
            <CardDescription>
              {!device.phone
                ? t("Not linked yet")
                : device.label
                  ? formatPhone(device.phone)
                  : t("No label")}
            </CardDescription>
          </div>
        </div>
        <CardAction>
          <DeviceStatusBadge device={device} />
        </CardAction>
      </CardHeader>
      <CardContent className="flex flex-1 flex-col gap-2 text-muted-foreground">
        <div className="flex min-w-0 items-center gap-2">
          <WebhookIcon className="size-4 shrink-0" />
          {device.webhook_url ? (
            <Tooltip>
              <TooltipTrigger
                render={<span className="truncate" tabIndex={0} />}
              >
                {device.webhook_url}
              </TooltipTrigger>
              <TooltipContent className="wrap-anywhere">
                {device.webhook_url}
              </TooltipContent>
            </Tooltip>
          ) : (
            t("No webhook")
          )}
        </div>
        {device.linked_at && (
          <div className="flex items-center gap-2">
            <CalendarPlusIcon className="size-4 shrink-0" />
            {t("Added {date}", { date: formatDateTime(device.linked_at) })}
          </div>
        )}
      </CardContent>
      <CardFooter className="gap-2 border-t bg-muted/50 py-3 [.border-t]:pt-3">
        {device.phone &&
          (device.connected ? (
            <>
              <Button
                size="sm"
                render={<Link to={devicePath(device.id)} />}
                nativeButton={false}
              >
                <InboxIcon data-icon="inline-start" />
                {t("Inbox")}
              </Button>
              <Button
                variant="outline"
                size="sm"
                render={<Link to={devicePath(device.id, "send")} />}
                nativeButton={false}
              >
                <SendIcon data-icon="inline-start" />
                {t("Send")}
              </Button>
            </>
          ) : (
            <SubmitButton
              type="button"
              size="sm"
              icon={RefreshCwIcon}
              pending={reconnect.isPending}
              onClick={() => reconnect.mutate()}
            >
              {t("Reconnect")}
            </SubmitButton>
          ))}
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                variant="ghost"
                size="icon-sm"
                className="ml-auto"
                aria-label={t("Actions for {name}", { name })}
              />
            }
          >
            <EllipsisIcon />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="min-w-44">
            {device.phone && (
              <>
                <DropdownMenuGroup>
                  <DropdownMenuItem onClick={() => setRenaming(true)}>
                    <TagIcon />
                    {t("Edit label")}
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={() => setEditingWebhook(true)}>
                    <WebhookIcon />
                    {t("Edit webhook")}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    render={<Link to={devicePath(device.id, "settings")} />}
                  >
                    <SettingsIcon />
                    {t("Settings")}
                  </DropdownMenuItem>
                </DropdownMenuGroup>
                <DropdownMenuSeparator />
              </>
            )}
            <DropdownMenuGroup>
              <DropdownMenuItem
                variant="destructive"
                onClick={() => setConfirming(true)}
              >
                <Trash2Icon />
                {t("Remove")}
              </DropdownMenuItem>
            </DropdownMenuGroup>
          </DropdownMenuContent>
        </DropdownMenu>
        <Dialog open={renaming} onOpenChange={setRenaming}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t("Edit label")}</DialogTitle>
              <DialogDescription>
                {t("Leave it empty to show the number again.")}
              </DialogDescription>
            </DialogHeader>
            <DeviceLabelForm
              device={device}
              onDone={() => setRenaming(false)}
            />
          </DialogContent>
        </Dialog>
        <Dialog open={editingWebhook} onOpenChange={setEditingWebhook}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t("Edit webhook")}</DialogTitle>
              <DialogDescription>
                {t("Relix sends incoming messages of {name} to this address.", {
                  name,
                })}
              </DialogDescription>
            </DialogHeader>
            <DeviceWebhookForm
              device={device}
              onDone={() => setEditingWebhook(false)}
            />
          </DialogContent>
        </Dialog>
        <ConfirmDialog
          open={confirming}
          onOpenChange={setConfirming}
          title={
            device.phone
              ? t("Remove {name}?", { name })
              : t("Remove this unfinished link?")
          }
          description={
            device.phone
              ? t(
                  "This signs the server out of the account. To use the number again, you'll have to link it again."
                )
              : t("Nothing was linked, so no account is affected.")
          }
          action={t("Remove")}
          onConfirm={() => remove.mutateAsync()}
        />
      </CardFooter>
    </Card>
  )
}
