import { CloudOffIcon } from "lucide-react"
import { Link, useNavigation } from "react-router"

import { AccountMenu } from "@/components/account-menu"
import { NumberSwitcher } from "@/components/number-switcher"
import { QuickSearch } from "@/components/quick-search"
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb"
import { Separator } from "@/components/ui/separator"
import { SidebarTrigger } from "@/components/ui/sidebar"
import { Spinner } from "@/components/ui/spinner"
import { t } from "@/i18n"
import { useLive } from "@/lib/live"
import { useCurrentPlace } from "@/lib/navigation"

export function TopBar() {
  const navigation = useNavigation()

  return (
    <header className="flex h-14 shrink-0 items-center gap-2 border-b bg-sidebar px-3 md:px-4">
      <div className="-ml-1 flex min-w-0 flex-1 items-center gap-2 overflow-hidden py-1 pl-1">
        <SidebarTrigger className="shrink-0" />
        <Separator
          orientation="vertical"
          className="mr-1 hidden sm:block data-vertical:h-5 data-vertical:self-center"
        />
        <CurrentPage />
        {navigation.state === "loading" && <Spinner className="shrink-0" />}
      </div>
      <QuickSearch />
      <div className="flex min-w-0 items-center justify-end gap-2 xl:flex-1">
        <ReconnectingNotice />
        <NumberSwitcher />
        <AccountMenu />
      </div>
    </header>
  )
}

function CurrentPage() {
  const { current, pathname } = useCurrentPlace()
  if (!current) return null
  const { section, label, path, icon: Icon } = current

  return (
    <Breadcrumb aria-label={t("Current page")} className="min-w-0">
      <BreadcrumbList className="flex-nowrap gap-1.5 sm:gap-1.5">
        <BreadcrumbItem className="hidden shrink-0 lg:inline-flex">
          {section}
        </BreadcrumbItem>
        <BreadcrumbSeparator className="hidden lg:block" />
        <BreadcrumbItem className="min-w-0 text-foreground">
          <Icon className="size-4 shrink-0 text-primary" />
          {pathname === path ? (
            <BreadcrumbPage className="truncate font-medium">
              {label}
            </BreadcrumbPage>
          ) : (
            <BreadcrumbLink
              className="truncate font-medium hover:underline"
              render={<Link to={path} />}
            >
              {label}
            </BreadcrumbLink>
          )}
        </BreadcrumbItem>
      </BreadcrumbList>
    </Breadcrumb>
  )
}

/** Stays hidden while updates arrive, so it only shows up when something is wrong. */
function ReconnectingNotice() {
  const lost = useLive((live) => live.connection === "closed")
  return (
    <span
      role="status"
      className="flex shrink-0 items-center gap-1.5 text-xs text-warning-foreground empty:hidden"
    >
      {lost && (
        <>
          <CloudOffIcon className="size-4" />
          <span className="sr-only 2xl:not-sr-only">{t("Reconnecting…")}</span>
        </>
      )}
    </span>
  )
}
