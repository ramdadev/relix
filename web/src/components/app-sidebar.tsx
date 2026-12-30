import { Link } from "react-router"

import { Logo } from "@/components/logo"
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  useSidebar,
} from "@/components/ui/sidebar"
import { t } from "@/i18n"
import { devicePath } from "@/lib/current-device"
import { useChats } from "@/lib/chats"
import { useUpdates } from "@/lib/queries"
import {
  NUMBER_GROUPS,
  SERVER_PAGES,
  TOOL_GROUPS,
  useCurrentPlace,
} from "@/lib/navigation"

export function AppSidebar() {
  const { pathname, deviceId, page } = useCurrentPlace()
  const { setOpenMobile } = useSidebar()
  const { data: chats = [] } = useChats(deviceId)
  const { data: updates } = useUpdates()
  const unread = chats.reduce(
    (total, chat) => total + (chat.archived ? 0 : chat.unread),
    0
  )

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader className="h-14 justify-center border-b py-0">
        <Link
          to="/"
          onClick={() => setOpenMobile(false)}
          className="flex items-center gap-2.5 rounded-sm px-2 outline-none group-data-[collapsible=icon]:px-0 focus-visible:ring-3 focus-visible:ring-sidebar-ring"
        >
          <Logo />
          <span className="font-heading text-lg font-semibold tracking-tight group-data-[collapsible=icon]:sr-only">
            Relix
          </span>
        </Link>
      </SidebarHeader>

      <SidebarContent className="gap-1 py-2">
        <NavGroup label={t("Server")}>
          {SERVER_PAGES.map(({ path, label, icon }) => (
            <NavItem
              key={path}
              to={path}
              label={label}
              icon={icon}
              active={pathname === path}
              note={
                path === "/system" && updates?.available
                  ? t("New version")
                  : undefined
              }
            />
          ))}
        </NavGroup>
        {deviceId &&
          NUMBER_GROUPS.map((group) => (
            <NavGroup key={group.label} label={group.label}>
              {group.pages.map((item) => (
                <NavItem
                  key={item.page}
                  to={devicePath(deviceId, item.page)}
                  label={item.label}
                  icon={item.icon}
                  active={page === item.page}
                  badge={item.page === "inbox" ? unread : 0}
                />
              ))}
            </NavGroup>
          ))}
        {TOOL_GROUPS.map((group) => (
          <NavGroup key={group.label} label={group.label}>
            {group.pages.map(({ path, label, icon }) => (
              <NavItem
                key={path}
                to={path}
                label={label}
                icon={icon}
                active={pathname === path}
              />
            ))}
          </NavGroup>
        ))}
      </SidebarContent>
      <SidebarRail />
    </Sidebar>
  )
}

function NavGroup({
  label,
  children,
}: {
  label: string
  children: React.ReactNode
}) {
  return (
    <SidebarGroup className="py-1">
      <SidebarGroupLabel className="h-7 tracking-wider uppercase">
        {label}
      </SidebarGroupLabel>
      <SidebarGroupContent>
        <SidebarMenu>{children}</SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  )
}

function NavItem({
  to,
  label,
  icon: Icon,
  active,
  badge = 0,
  note,
}: {
  to: string
  label: string
  icon: React.ComponentType
  active: boolean
  badge?: number
  note?: string
}) {
  const { setOpenMobile } = useSidebar()
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        tooltip={note ? `${label} · ${note}` : label}
        isActive={active}
        className="data-active:bg-sidebar-primary data-active:text-sidebar-primary-foreground data-active:hover:bg-sidebar-primary data-active:hover:text-sidebar-primary-foreground"
        render={
          <Link
            to={to}
            onClick={() => setOpenMobile(false)}
            aria-current={active ? "page" : undefined}
          />
        }
      >
        <Icon />
        <span>{label}</span>
      </SidebarMenuButton>
      {note && (
        <SidebarMenuBadge className="bg-info text-info-foreground peer-hover/menu-button:text-info-foreground peer-data-active/menu-button:text-info-foreground">
          {note}
        </SidebarMenuBadge>
      )}
      {badge > 0 && (
        <SidebarMenuBadge
          className="bg-primary text-primary-foreground peer-hover/menu-button:text-primary-foreground peer-data-active/menu-button:text-primary-foreground"
          aria-label={t("{count} unread", { count: badge })}
        >
          {badge > 99 ? "99+" : badge}
        </SidebarMenuBadge>
      )}
    </SidebarMenuItem>
  )
}
