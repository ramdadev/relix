import { MonitorIcon, MoonIcon, SunIcon } from "lucide-react"
import { useNavigation } from "react-router"

import { AccountMenu } from "@/components/account-menu"
import { NumberSwitcher } from "@/components/number-switcher"
import { useTheme } from "@/components/theme-provider"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { SidebarTrigger } from "@/components/ui/sidebar"
import { Spinner } from "@/components/ui/spinner"
import { useLive } from "@/lib/live"
import { NUMBER_GROUPS, TOOL_GROUPS, useCurrentPlace } from "@/lib/navigation"

export function TopBar() {
  const { page, pathname } = useCurrentPlace()
  const navigation = useNavigation()
  const section =
    NUMBER_GROUPS.find((group) =>
      group.pages.some((item) => item.page === page)
    ) ??
    TOOL_GROUPS.find((group) =>
      group.pages.some((item) => item.path === pathname)
    )

  return (
    <header className="flex h-14 shrink-0 items-center gap-2 border-b bg-sidebar px-3 md:px-4">
      <SidebarTrigger />
      <span className="hidden text-sm text-muted-foreground md:block">
        {section?.label ?? "Server"}
      </span>
      {navigation.state === "loading" && <Spinner />}
      <div className="ml-auto flex min-w-0 items-center gap-1.5">
        <ReconnectingNotice />
        <NumberSwitcher />
        <ThemeMenu />
        <AccountMenu />
      </div>
    </header>
  )
}

/** Stays hidden while updates arrive, so it only shows up when something is wrong. */
function ReconnectingNotice() {
  const lost = useLive((live) => live.connection === "closed")
  return (
    <span role="status" className="px-2 text-xs text-warning-foreground">
      {lost && "Reconnecting…"}
    </span>
  )
}

function ThemeMenu() {
  const { theme, setTheme } = useTheme()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon" aria-label="Theme" />}
      >
        <SunIcon className="dark:hidden" />
        <MoonIcon className="hidden dark:block" />
      </DropdownMenuTrigger>
      <DropdownMenuContent className="min-w-40" align="end">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Theme</DropdownMenuLabel>
          <DropdownMenuRadioGroup value={theme} onValueChange={setTheme}>
            <DropdownMenuRadioItem value="light">
              <SunIcon />
              Light
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="dark">
              <MoonIcon />
              Dark
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="system">
              <MonitorIcon />
              System
            </DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
