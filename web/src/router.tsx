import { createBrowserRouter, Navigate } from "react-router"

import { AppLayout } from "@/components/app-layout"
import { DeviceLayout } from "@/components/device-layout"
import { FullPagePreloader } from "@/components/preloader"
import { RouteError } from "@/components/route-error"
import { LoginPage } from "@/pages/login"
import { NotFoundPage } from "@/pages/not-found"

type PageModule = { default: React.ComponentType }

const page = (load: () => Promise<PageModule>) => async () => ({
  Component: (await load()).default,
})

export const router = createBrowserRouter([
  {
    ErrorBoundary: RouteError,
    HydrateFallback: FullPagePreloader,
    children: [
      { path: "/login", Component: LoginPage },
      {
        Component: AppLayout,
        children: [
          { index: true, lazy: page(() => import("@/pages/overview")) },
          { path: "devices", lazy: page(() => import("@/pages/devices")) },
          { path: "system", lazy: page(() => import("@/pages/system")) },
          { path: "ai", lazy: page(() => import("@/pages/ai")) },
          {
            path: "integrations",
            lazy: page(() => import("@/pages/integrations")),
          },
          {
            path: "developer",
            lazy: page(() => import("@/pages/developer")),
          },
          {
            path: "d/:deviceId",
            Component: DeviceLayout,
            children: [
              { index: true, element: <Navigate to="inbox" replace /> },
              {
                path: "inbox/:chat?",
                lazy: page(() => import("@/pages/inbox")),
              },
              { path: "send", lazy: page(() => import("@/pages/send")) },
              {
                path: "broadcast",
                lazy: page(() => import("@/pages/broadcast")),
              },
              {
                path: "broadcast/new",
                lazy: page(() => import("@/pages/broadcast/new")),
              },
              {
                path: "broadcast/:broadcast",
                lazy: page(() => import("@/pages/broadcast/detail")),
              },
              { path: "outbox", lazy: page(() => import("@/pages/outbox")) },
              { path: "status", lazy: page(() => import("@/pages/status")) },
              { path: "groups", lazy: page(() => import("@/pages/groups")) },
              {
                path: "groups/:jid",
                lazy: page(() => import("@/pages/group-detail")),
              },
              {
                path: "channels",
                lazy: page(() => import("@/pages/channels")),
              },
              {
                path: "contacts",
                lazy: page(() => import("@/pages/contacts")),
              },
              { path: "profile", lazy: page(() => import("@/pages/profile")) },
              {
                path: "settings",
                lazy: page(() => import("@/pages/device-settings")),
              },
            ],
          },
          { path: "*", Component: NotFoundPage },
        ],
      },
    ],
  },
])
