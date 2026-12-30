import {
  CheckIcon,
  ChevronsUpDownIcon,
  PlusIcon,
  SmartphoneIcon,
  WifiOffIcon,
} from "lucide-react"
import { Link, useSearchParams } from "react-router"

import { ContactAvatar } from "@/components/contact-avatar"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { t } from "@/i18n"
import { devicePath } from "@/lib/current-device"
import { deviceName, formatPhone } from "@/lib/format"
import { DEVELOPER_PATH, useCurrentPlace } from "@/lib/navigation"
import type { Device } from "@/lib/types"

export function NumberSwitcher() {
  const { linked, deviceId, pathname, page = "inbox" } = useCurrentPlace()
  const [params] = useSearchParams()
  const current = linked.find((device) => device.id === deviceId)

  /** The playground stays open; other pages open for the chosen number. */
  const linkTo = (id: string) => {
    if (pathname !== DEVELOPER_PATH) return devicePath(id, page)
    const next = new URLSearchParams(params)
    next.set("device", id)
    return `?${next}`
  }

  if (!current) {
    return (
      <Button
        variant="outline"
        className="bg-card"
        render={<Link to="/devices" />}
        nativeButton={false}
      >
        <SmartphoneIcon data-icon="inline-start" />
        {t("Link a number")}
      </Button>
    )
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant="outline"
            className="h-9 min-w-0 shrink justify-start gap-2 bg-card pr-2 pl-1.5 sm:min-w-44"
            aria-label={t("Switch number, now {name}, {state}", {
              name: deviceName(current),
              state: stateOf(current),
            })}
          />
        }
      >
        <NumberAvatar device={current} />
        <span className="hidden max-w-40 truncate tabular-nums sm:block">
          {deviceName(current)}
        </span>
        {!current.connected && <WifiOffIcon className="text-destructive" />}
        <ChevronsUpDownIcon
          data-icon="inline-end"
          className="ml-auto text-muted-foreground"
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent className="min-w-64" align="end">
        <DropdownMenuGroup>
          <DropdownMenuLabel>{t("Switch number")}</DropdownMenuLabel>
          {linked.map((device) => (
            <DropdownMenuItem
              key={device.id}
              render={<Link to={linkTo(device.id)} />}
            >
              <NumberAvatar device={device} />
              <div className="grid min-w-0 flex-1 leading-tight tabular-nums">
                <span className="truncate font-medium">
                  {deviceName(device)}
                </span>
                <span className="truncate text-xs text-muted-foreground">
                  {device.label
                    ? `${formatPhone(device.id)} · ${stateOf(device)}`
                    : stateOf(device)}
                </span>
              </div>
              {device.id === current.id && <CheckIcon className="ml-auto" />}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          <DropdownMenuItem render={<Link to="/devices" />}>
            <PlusIcon />
            {t("Add or manage numbers")}
          </DropdownMenuItem>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function NumberAvatar({ device }: { device: Device }) {
  return (
    <ContactAvatar
      jid={device.id}
      name={deviceName(device)}
      className="size-6 text-xs"
    />
  )
}

const stateOf = (device: Device) =>
  device.connected ? t("Connected") : t("Offline")
