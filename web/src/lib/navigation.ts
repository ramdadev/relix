import {
  BotIcon,
  CircleDashedIcon,
  ClockIcon,
  CodeXmlIcon,
  ContactIcon,
  InboxIcon,
  LayoutDashboardIcon,
  MegaphoneIcon,
  RadioIcon,
  SendIcon,
  SettingsIcon,
  SmartphoneIcon,
  UserIcon,
  UsersIcon,
  WebhookIcon,
} from "lucide-react"
import { useLocation, useMatch, useSearchParams } from "react-router"

import { preferredDevice } from "@/lib/current-device"
import { useDevices } from "@/lib/queries"

export const SERVER_PAGES = [
  { path: "/", label: "Overview", icon: LayoutDashboardIcon },
  { path: "/devices", label: "Devices", icon: SmartphoneIcon },
]

export const DEVELOPER_PATH = "/developer"

/** Pages for the whole server, listed below the pages of a number. */
export const TOOL_GROUPS = [
  {
    label: "Automation",
    pages: [
      { path: "/ai", label: "AI auto-reply", icon: BotIcon },
      { path: "/integrations", label: "Integrations", icon: WebhookIcon },
    ],
  },
  {
    label: "Developer",
    pages: [
      { path: DEVELOPER_PATH, label: "API playground", icon: CodeXmlIcon },
    ],
  },
]

/** Pages under /d/:deviceId, grouped as they appear in the sidebar. */
export const NUMBER_GROUPS = [
  {
    label: "Messages",
    pages: [
      { page: "inbox", label: "Inbox", icon: InboxIcon },
      { page: "send", label: "Send message", icon: SendIcon },
      { page: "broadcast", label: "Broadcast", icon: MegaphoneIcon },
      { page: "outbox", label: "Scheduled & queue", icon: ClockIcon },
      { page: "status", label: "Status", icon: CircleDashedIcon },
    ],
  },
  {
    label: "People",
    pages: [
      { page: "contacts", label: "Contacts", icon: ContactIcon },
      { page: "groups", label: "Groups", icon: UsersIcon },
      { page: "channels", label: "Channels", icon: RadioIcon },
    ],
  },
  {
    label: "This number",
    pages: [
      { page: "profile", label: "Profile & privacy", icon: UserIcon },
      { page: "settings", label: "Device settings", icon: SettingsIcon },
    ],
  },
]

/** Where the user is: the page, and the number that number pages act on. */
export function useCurrentPlace() {
  const { data: devices = [] } = useDevices()
  const { pathname } = useLocation()
  const [params] = useSearchParams()
  const match = useMatch("/d/:deviceId/*")
  const linked = devices.filter((device) => device.phone)

  return {
    pathname,
    linked,
    deviceId:
      match?.params.deviceId ??
      linked.find((device) => device.id === params.get("device"))?.id ??
      preferredDevice(linked)?.id,
    page: match ? match.params["*"]?.split("/")[0] : undefined,
  }
}
