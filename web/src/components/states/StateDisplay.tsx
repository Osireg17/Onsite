import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
} from '@/components/ui/empty'

type StateDisplayProps = {
  icon: LucideIcon
  label?: string
  title: string
  description: string
  actions?: ReactNode
}

/**
 * The page-scale empty/error/not-found state: a centred icon, headline and
 * description that fills most of the viewport.
 *
 * Built on the Empty primitive for its slots and spacing, but deliberately
 * keeps an <h1> rather than EmptyTitle. EmptyTitle renders a div, which is
 * right for a small in-card empty but would leave a full-page state with no
 * heading for a screen reader to navigate to. The sizing overrides are what
 * scale Empty from its in-card default up to page scale.
 */
export function StateDisplay({
  icon: Icon,
  label,
  title,
  description,
  actions,
}: StateDisplayProps) {
  return (
    <Empty className="min-h-[60svh] px-6 py-16 sm:px-10">
      <EmptyHeader className="max-w-md gap-0">
        <EmptyMedia
          variant="icon"
          className="mb-6 size-auto rounded-2xl bg-primary/10 p-4 text-primary [&_svg:not([class*='size-'])]:size-7"
        >
          <Icon aria-hidden="true" />
        </EmptyMedia>

        {label ? (
          <p className="mb-3 text-sm font-semibold tracking-widest text-brand-accent-text uppercase">
            {label}
          </p>
        ) : null}

        <h1 className="text-3xl font-bold tracking-tight text-balance sm:text-4xl">
          {title}
        </h1>

        <EmptyDescription className="mt-4 text-base leading-7">
          {description}
        </EmptyDescription>
      </EmptyHeader>

      {actions ? (
        <EmptyContent className="mt-4 max-w-none flex-row flex-wrap items-center justify-center gap-3">
          {actions}
        </EmptyContent>
      ) : null}
    </Empty>
  )
}
