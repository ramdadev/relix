import {
  BanIcon,
  CheckCheckIcon,
  CheckIcon,
  ClockIcon,
  EyeIcon,
  PauseIcon,
  PhoneOffIcon,
  PlayIcon,
  QrCodeIcon,
  RepeatIcon,
  SendIcon,
  SkipForwardIcon,
  TimerOffIcon,
  TriangleAlertIcon,
  WifiIcon,
  WifiOffIcon,
} from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { t } from "@/i18n"
import type {
  Broadcast,
  Device,
  OutboxStatus,
  RecipientStatus,
  Repeating,
  RepeatingRun,
} from "@/lib/types"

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
  sending: { variant: "info", icon: SendIcon, label: t("Sending") },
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

const BROADCAST_STATUS = {
  running: { variant: "info", icon: PlayIcon, label: t("Running") },
  paused: { variant: "warning", icon: PauseIcon, label: t("Paused") },
  finished: { variant: "success", icon: CheckIcon, label: t("Finished") },
  cancelled: OUTBOX_STATUS.cancelled,
} as const

export function BroadcastStatusBadge({
  status,
}: {
  status: Broadcast["status"]
}) {
  const { variant, icon: Icon, label } = BROADCAST_STATUS[status]
  return (
    <Badge variant={variant}>
      <Icon data-icon="inline-start" />
      {label}
    </Badge>
  )
}

export const RECIPIENT_STATUS = {
  pending: { ...OUTBOX_STATUS.pending, variant: "outline" },
  sent: { ...OUTBOX_STATUS.sent, variant: "secondary" },
  delivered: {
    variant: "info",
    icon: CheckCheckIcon,
    label: t("Delivered"),
  },
  read: { variant: "success", icon: EyeIcon, label: t("Read") },
  failed: OUTBOX_STATUS.failed,
  skipped: {
    variant: "warning",
    icon: PhoneOffIcon,
    label: t("Not on WhatsApp"),
  },
} as const

export function RecipientStatusBadge({ status }: { status: RecipientStatus }) {
  const { variant, icon: Icon, label } = RECIPIENT_STATUS[status]
  return (
    <Badge variant={variant}>
      <Icon data-icon="inline-start" />
      {label}
    </Badge>
  )
}

const REPEATING_STATUS = {
  active: { variant: "info", icon: RepeatIcon, label: t("Repeating") },
  paused: BROADCAST_STATUS.paused,
  finished: BROADCAST_STATUS.finished,
} as const

export function RepeatingStatusBadge({
  status,
}: {
  status: Repeating["status"]
}) {
  const { variant, icon: Icon, label } = REPEATING_STATUS[status]
  return (
    <Badge variant={variant}>
      <Icon data-icon="inline-start" />
      {label}
    </Badge>
  )
}

const RUN_STATUS = {
  sending: OUTBOX_STATUS.sending,
  sent: OUTBOX_STATUS.sent,
  failed: OUTBOX_STATUS.failed,
  skipped: {
    variant: "outline",
    icon: SkipForwardIcon,
    label: t("Skipped"),
  },
} as const

export function RepeatingRunBadge({
  status,
}: {
  status: RepeatingRun["status"]
}) {
  const { variant, icon: Icon, label } = RUN_STATUS[status]
  return (
    <Badge variant={variant}>
      <Icon data-icon="inline-start" />
      {label}
    </Badge>
  )
}
