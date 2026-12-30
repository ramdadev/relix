import {
  BanIcon,
  CheckIcon,
  ClockIcon,
  QrCodeIcon,
  TimerOffIcon,
  TriangleAlertIcon,
  WifiIcon,
  WifiOffIcon,
} from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { t } from "@/i18n"
import type { Device, OutboxStatus } from "@/lib/types"

function deviceStatus(device: Device) {
  if (device.logged_in && device.connected) {
    return {
      variant: "success",
      icon: WifiIcon,
      label: t("Connected"),
    } as const
  }
  if (device.phone) {
    return {
      variant: "destructive",
      icon: WifiOffIcon,
      label: t("Offline"),
    } as const
  }
  if (device.connected) {
    return {
      variant: "warning",
      icon: QrCodeIcon,
      label: t("Waiting to link"),
    } as const
  }
  return {
    variant: "outline",
    icon: TimerOffIcon,
    label: t("Link expired"),
  } as const
}

export function DeviceStatusBadge({ device }: { device: Device }) {
  const { variant, icon: Icon, label } = deviceStatus(device)
  return (
    <Badge variant={variant}>
      <Icon data-icon="inline-start" />
      {label}
    </Badge>
  )
}

const OUTBOX_STATUS = {
  pending: { variant: "warning", icon: ClockIcon, label: t("Pending") },
  sent: { variant: "success", icon: CheckIcon, label: t("Sent") },
  failed: {
    variant: "destructive",
    icon: TriangleAlertIcon,
    label: t("Failed"),
  },
  cancelled: { variant: "outline", icon: BanIcon, label: t("Cancelled") },
} as const

export function OutboxStatusBadge({ status }: { status: OutboxStatus }) {
  const { variant, icon: Icon, label } = OUTBOX_STATUS[status]
  return (
    <Badge variant={variant}>
      <Icon data-icon="inline-start" />
      {label}
    </Badge>
  )
}
