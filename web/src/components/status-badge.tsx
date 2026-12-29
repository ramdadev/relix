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
import type { Device, OutboxStatus } from "@/lib/types"

function deviceStatus(device: Device) {
  if (device.logged_in && device.connected) {
    return { variant: "success", icon: WifiIcon, label: "Connected" } as const
  }
  if (device.phone) {
    return {
      variant: "destructive",
      icon: WifiOffIcon,
      label: "Offline",
    } as const
  }
  if (device.connected) {
    return {
      variant: "warning",
      icon: QrCodeIcon,
      label: "Waiting to link",
    } as const
  }
  return {
    variant: "outline",
    icon: TimerOffIcon,
    label: "Link expired",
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
  pending: { variant: "warning", icon: ClockIcon },
  sent: { variant: "success", icon: CheckIcon },
  failed: { variant: "destructive", icon: TriangleAlertIcon },
  cancelled: { variant: "outline", icon: BanIcon },
} as const

export function OutboxStatusBadge({ status }: { status: OutboxStatus }) {
  const { variant, icon: Icon } = OUTBOX_STATUS[status]
  return (
    <Badge variant={variant} className="capitalize">
      <Icon data-icon="inline-start" />
      {status}
    </Badge>
  )
}
