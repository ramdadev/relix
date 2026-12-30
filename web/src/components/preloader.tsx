import { useEffect, useState } from "react"
import { useLocation, useNavigation } from "react-router"

import { Logo } from "@/components/logo"
import { t } from "@/i18n"
import { cn } from "@/lib/utils"

/** Long enough to be seen when a page opens at once, short enough not to be in the way. */
const MIN_VISIBLE = 450

/** The Relix logo with a moving bar. */
function Preloader({ className }: { className?: string }) {
  return (
    <div
      role="status"
      className={cn(
        "flex flex-col items-center justify-center gap-4",
        className
      )}
    >
      <Logo className="size-12 motion-safe:animate-preloader-logo" />
      <span
        aria-hidden
        className="h-1 w-24 overflow-hidden rounded-full bg-primary/15"
      >
        <span className="block h-full w-1/2 rounded-full bg-primary motion-safe:animate-preloader-bar" />
      </span>
      <span className="sr-only">{t("Loading")}</span>
    </div>
  )
}

/** Shown before there is anything else to show. */
export const FullPagePreloader = () => (
  <Preloader className="min-h-svh bg-background" />
)

/** Opening another chat stays on the same page. */
const pageOf = (pathname: string) =>
  pathname.replace(/(\/inbox)\/.*$/, "$1").replace(/\/$/, "")

/** Covers the content on every change of page. Goes in a `relative` parent. */
export function PagePreloader() {
  const current = pageOf(useLocation().pathname)
  const { location } = useNavigation()
  const target = location ? pageOf(location.pathname) : current
  return <Cover key={target} loading={target !== current} />
}

function Cover({ loading }: { loading: boolean }) {
  const [seen, setSeen] = useState(false)
  const [gone, setGone] = useState(false)
  const done = seen && !loading

  useEffect(() => {
    const timer = setTimeout(() => setSeen(true), MIN_VISIBLE)
    return () => clearTimeout(timer)
  }, [])

  if (gone) return null
  return (
    <div
      className={cn(
        "absolute inset-0 z-20 bg-background transition-opacity duration-200",
        done && "pointer-events-none opacity-0"
      )}
      onTransitionEnd={() => done && setGone(true)}
    >
      <Preloader className="h-full" />
    </div>
  )
}
