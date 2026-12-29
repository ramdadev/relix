import { QueryClientProvider } from "@tanstack/react-query"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { RouterProvider } from "react-router/dom"

import "./index.css"
import { ThemeProvider } from "@/components/theme-provider"
import { Toaster } from "@/components/ui/toast"
import { TooltipProvider } from "@/components/ui/tooltip"
import { auth } from "@/lib/api"
import { queryClient } from "@/lib/queries"
import { router } from "@/router"

// Older versions kept the API key here; sign-in now uses a session cookie.
localStorage.removeItem("relix_api_key")
auth.load()

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider storageKey="relix_theme">
      <QueryClientProvider client={queryClient}>
        <TooltipProvider>
          <Toaster>
            <RouterProvider router={router} />
          </Toaster>
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>
)
