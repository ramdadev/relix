import {
  BotIcon,
  CircleDashedIcon,
  ClockIcon,
  CodeXmlIcon,
  ContactIcon,
  HeartPulseIcon,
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

import { t } from "@/i18n"
import { devicePath, preferredDevice } from "@/lib/current-device"
import { useDevices } from "@/lib/queries"

export const SERVER_PAGES = [
  { path: "/", label: t("Overview"), icon: LayoutDashboardIcon },
  { path: "/devices", label: t("Devices"), icon: SmartphoneIcon },
  { path: "/system", label: t("Server health"), icon: HeartPulseIcon },
]

export const DEVELOPER_PATH = "/developer"

/** Pages for the whole server, listed below the pages of a number. */
export const TOOL_GROUPS = [
  {
    label: t("Automation"),
    pages: [
      { path: "/ai", label: t("AI auto-reply"), icon: BotIcon },
      { path: "/integrations", label: t("Integrations"), icon: WebhookIcon },
    ],
  },
  {
    label: t("Developer"),
    pages: [
      { path: DEVELOPER_PATH, label: t("API playground"), icon: CodeXmlIcon },
    ],
  },
]

/** Pages under /d/:deviceId, grouped as they appear in the sidebar. */
export const NUMBER_GROUPS = [
  {
    label: t("Messages"),
    pages: [
      { page: "inbox", label: t("Inbox"), icon: InboxIcon },
      { page: "send", label: t("Send message"), icon: SendIcon },
      { page: "broadcast", label: t("Broadcast"), icon: MegaphoneIcon },
      { page: "outbox", label: t("Scheduled & queue"), icon: ClockIcon },
      { page: "status", label: t("Status"), icon: CircleDashedIcon },
    ],
  },
  {
    label: t("People"),
    pages: [
      { page: "contacts", label: t("Contacts"), icon: ContactIcon },
      { page: "groups", label: t("Groups"), icon: UsersIcon },
      { page: "channels", label: t("Channels"), icon: RadioIcon },
    ],
  },
  {
    label: t("This number"),
    pages: [
      { page: "profile", label: t("Profile & privacy"), icon: UserIcon },
      { page: "settings", label: t("Device settings"), icon: SettingsIcon },
    ],
  },
]

/** The menu entry of a page, and the group it is listed in. */
function findPage(pathname: string, deviceId?: string, page?: string) {
  if (deviceId && page) {
    for (const group of NUMBER_GROUPS) {
      const item = group.pages.find((entry) => entry.page === page)
      if (item) {
        const path = devicePath(deviceId, page)
        return { ...item, path, section: group.label }
      }
    }
    return
  }
  for (const group of [
    { label: t("Server"), pages: SERVER_PAGES },
    ...TOOL_GROUPS,
  ]) {
    const item = group.pages.find(({ path }) => path === pathname)
    if (item) return { ...item, section: group.label }
  }
}

/** Where the user is: the page, and the number that number pages act on. */
export function useCurrentPlace() {
  const { data: devices = [] } = useDevices()
  const { pathname } = useLocation()
  const [params] = useSearchParams()
  const match = useMatch("/d/:deviceId/*")
  const linked = devices.filter((device) => device.phone)

  const deviceId =
    match?.params.deviceId ??
    linked.find((device) => device.id === params.get("device"))?.id ??
    preferredDevice(linked)?.id
  const page = match ? match.params["*"]?.split("/")[0] : undefined

  return {
    pathname,
    linked,
    deviceId,
    page,
    current: findPage(pathname, deviceId, page),
  }
}
