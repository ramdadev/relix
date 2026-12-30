import { SmartphoneIcon, WifiOffIcon } from "lucide-react"
import { useEffect } from "react"
import { Link, Outlet } from "react-router"

import { ScrollArea } from "@/components/ui/scroll-area"
import { EmptyState, QueryState } from "@/components/query-state"
import { SubmitButton } from "@/components/submit-button"
import {
  Alert,
  AlertAction,
  AlertDescription,
  AlertTitle,
} from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { t } from "@/i18n"
import { rememberDeviceId, useDeviceId } from "@/lib/current-device"
import { deviceName, formatPhone } from "@/lib/format"
import { keys, useAction, useDeviceApi, useDevices } from "@/lib/queries"

export function DeviceLayout() {
  const deviceId = useDeviceId()
  const devices = useDevices()
  const device = devices.data?.find((item) => item.id === deviceId)
  const linked = !!device?.phone

  useEffect(() => {
    if (linked) rememberDeviceId(deviceId)
  }, [linked, deviceId])

  if (!devices.data) {
    return (
      <div className="p-8">
        <QueryState query={devices}>{() => null}</QueryState>
      </div>
    )
  }

  if (!device || !linked) {
    return (
      <EmptyState
        icon={SmartphoneIcon}
        title={
          device ? t("This number isn't linked yet") : t("Number not found")
        }
        description={
          device
            ? t("Finish linking it from the Devices page.")
            : t("{number} isn't linked to this server.", {
                number: formatPhone(deviceId),
              })
        }
      >
        <Button render={<Link to="/devices" />} nativeButton={false}>
          {t("Go to devices")}
        </Button>
      </EmptyState>
    )
  }

  return (
    <div className="flex h-full flex-col">
      {!device.connected && (
        <OfflineNotice deviceId={deviceId} name={deviceName(device)} />
      )}
      <ScrollArea className="min-h-0 flex-1">
        {/* Remounts pages when the number changes, so no form state carries over. */}
        <Outlet key={deviceId} />
      </ScrollArea>
    </div>
  )
}

function OfflineNotice({ deviceId, name }: { deviceId: string; name: string }) {
  const device = useDeviceApi(deviceId)
  const reconnect = useAction(device.reconnect, {
    success: t("Reconnecting"),
    invalidate: [keys.devices],
  })

  return (
    <Alert
      variant="destructive"
      className="shrink-0 border-x-0 border-t-0 md:px-6"
    >
      <WifiOffIcon />
      <AlertTitle>{t("{name} is offline", { name })}</AlertTitle>
      <AlertDescription>
        {t("Messages can't be sent or received until it reconnects.")}
      </AlertDescription>
      <AlertAction>
        <SubmitButton
          type="button"
          size="xs"
          variant="outline"
          pending={reconnect.isPending}
          onClick={() => reconnect.mutate()}
        >
          {t("Reconnect")}
        </SubmitButton>
      </AlertAction>
    </Alert>
  )
}
