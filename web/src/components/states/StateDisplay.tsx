import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'

type StateDisplayProps = {
  icon: LucideIcon
  label?: string
  title: string
  description: string
  actions?: ReactNode
}

export function StateDisplay({
  icon: Icon,
  label,
  title,
  description,
  actions,
}: StateDisplayProps) {
  return (
    <section className="flex min-h-[60svh] items-center justify-center px-6 py-16 text-center sm:px-10">
      <div className="flex max-w-md flex-col items-center">
        <div className="mb-6 rounded-2xl bg-primary/10 p-4">
          <Icon aria-hidden="true" className="size-7 text-primary" />
        </div>
        {label ? (
          <p className="mb-3 text-sm font-semibold tracking-widest text-brand-accent-text uppercase">
            {label}
          </p>
        ) : null}
        <h1 className="text-3xl font-bold tracking-tight text-balance sm:text-4xl">
          {title}
        </h1>
        <p className="mt-4 text-base leading-7 text-muted-foreground">
          {description}
        </p>
        {actions ? (
          <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
            {actions}
          </div>
        ) : null}
      </div>
    </section>
  )
}
