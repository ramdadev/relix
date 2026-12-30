import { useEffect, useRef, useState } from "react"
import { Link } from "react-router"

import { SearchField } from "@/components/search-field"
import { Card } from "@/components/ui/card"
import {
  Item,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item"
import { ScrollArea } from "@/components/ui/scroll-area"
import { t } from "@/i18n"
import {
  searchEndpoints,
  type Endpoint,
  type EndpointGroup,
} from "@/lib/openapi"
import { cn } from "@/lib/utils"
import { MethodBadge } from "@/pages/developer/method-badge"

export function EndpointList({
  groups,
  selected,
  linkTo,
  className,
}: {
  groups: EndpointGroup[]
  selected: Endpoint
  linkTo: (endpoint: Endpoint) => string
  className?: string
}) {
  const [search, setSearch] = useState("")
  const found = searchEndpoints(groups, search)
  const current = useRef<HTMLAnchorElement>(null)

  // Opening a link to an endpoint far down the list should show it there too.
  useEffect(() => {
    const list = current.current?.closest("[data-slot=scroll-area-viewport]")
    if (!current.current || !list) return
    const offset =
      current.current.getBoundingClientRect().top -
      list.getBoundingClientRect().top
    if (offset > list.clientHeight / 2) {
      list.scrollTop += offset - list.clientHeight / 3
    }
  }, [])

  return (
    <Card
      className={cn(
        "gap-0 py-0 lg:sticky lg:top-4 lg:h-[calc(100svh-5.5rem)]",
        className
      )}
    >
      <div className="border-b p-3">
        <SearchField
          label={t("Search endpoints")}
          value={search}
          onChange={setSearch}
        />
      </div>
      <ScrollArea className="min-h-0 flex-1">
        <nav
          aria-label={t("Endpoints")}
          className="flex flex-col gap-3 p-2 pr-3"
        >
          {found.length === 0 && (
            <div className="p-4 text-center text-sm text-muted-foreground">
              {t("No endpoint matches that.")}
            </div>
          )}
          {found.map((group) => (
            <div key={group.name} className="flex flex-col gap-0.5">
              <div className="px-2 py-1 text-xs font-medium tracking-wider text-muted-foreground uppercase">
                {group.name}
              </div>
              {group.endpoints.map((endpoint) => {
                const active = endpoint.id === selected.id
                return (
                  <Item
                    key={endpoint.id}
                    size="xs"
                    className={cn(
                      "flex-nowrap items-start px-2",
                      active &&
                        "bg-sidebar-primary [a]:hover:bg-sidebar-primary"
                    )}
                    render={
                      <Link
                        ref={active ? current : undefined}
                        to={linkTo(endpoint)}
                        aria-current={active ? "page" : undefined}
                      />
                    }
                  >
                    <ItemMedia className="translate-y-0!">
                      <MethodBadge endpoint={endpoint} />
                    </ItemMedia>
                    <ItemContent className="min-w-0">
                      <ItemTitle className="line-clamp-2 w-auto text-[0.8125rem]">
                        {endpoint.summary}
                      </ItemTitle>
                      <ItemDescription className="line-clamp-none font-mono text-[0.6875rem] wrap-anywhere">
                        {endpoint.path.replace("/api/devices/{id}/", "…/")}
                      </ItemDescription>
                    </ItemContent>
                  </Item>
                )
              })}
            </div>
          ))}
        </nav>
      </ScrollArea>
    </Card>
  )
}
