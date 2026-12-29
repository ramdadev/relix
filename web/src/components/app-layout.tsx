import { useEffect } from "react"
import { Navigate, Outlet, useLocation } from "react-router"

import { ScrollArea } from "@/components/ui/scroll-area"
import { AppSidebar } from "@/components/app-sidebar"
import { TopBar } from "@/components/top-bar"
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar"
import { Spinner } from "@/components/ui/spinner"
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
    return (
      <div className="grid min-h-svh place-items-center">
        <Spinner />
      </div>
    )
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
        <ScrollArea className="min-h-0 flex-1">
          <Outlet />
        </ScrollArea>
      </SidebarInset>
    </SidebarProvider>
  )
}
