export function Page({
  title,
  description,
  actions,
  children,
}: {
  title: string
  description?: string
  actions?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <div className="flex min-h-full flex-col">
      <title>{`${title} · Relix`}</title>
      <header className="flex flex-wrap items-center justify-between gap-4 px-4 pt-5 md:px-6 md:pt-6">
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="font-heading text-2xl font-semibold tracking-tight text-balance">
            {title}
          </h1>
          {description && (
            <p className="text-sm text-muted-foreground">{description}</p>
          )}
        </div>
        {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
      </header>
      <div className="flex flex-1 flex-col gap-4 p-4 md:p-6">{children}</div>
    </div>
  )
}
