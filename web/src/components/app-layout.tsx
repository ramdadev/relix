import { useEffect } from "react"
import { Navigate, Outlet, useLocation } from "react-router"

import { ScrollArea } from "@/components/ui/scroll-area"
import { AppSidebar } from "@/components/app-sidebar"
import { FullPagePreloader, PagePreloader } from "@/components/preloader"
import { TopBar } from "@/components/top-bar"
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar"
import { useAuth } from "@/lib/auth"
import { clearLive, connectLive } from "@/lib/live"
import { queryClient } from "@/lib/queries"

export function AppLayout() {
  const { status } = useAuth()
  const location = useLocation()

  useEffect(() => {
    if (status === "signed-in") return connectLive()
    if (status === "loading" || status === "error") return
    queryClient.clear()
    clearLive()
  }, [status])

  if (status === "loading") {
    return <FullPagePreloader />
  }
  if (status !== "signed-in") {
    const from = location.pathname + location.search
    return <Navigate to="/login" state={{ from }} replace />
  }

  return (
    <SidebarProvider>
      <AppSidebar />
      <SidebarInset className="h-svh min-w-0 overflow-hidden">
        <TopBar />
        <div className="relative flex min-h-0 flex-1 flex-col">
          <ScrollArea className="min-h-0 flex-1">
            <Outlet />
          </ScrollArea>
          <PagePreloader />
        </div>
      </SidebarInset>
    </SidebarProvider>
  )
}
