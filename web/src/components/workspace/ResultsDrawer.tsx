import { ChevronDown, ChevronUp } from 'lucide-react'
import type { ReactNode } from 'react'
import type { SubmissionResult } from '@/lib/types'
import { cn } from '@/lib/utils'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { ResultsPanel } from './ResultsPanel'

interface ResultsDrawerProps {
  result: SubmissionResult | null
  isSubmitting: boolean
  open: boolean
  onToggle: () => void
}

/**
 * Bottom drawer of the editor column: a header bar that is always visible plus
 * a collapsible body holding the full test results.
 *
 * The bar stays mounted whether or not the drawer is open so that the results
 * are discoverable before the first run and reachable in one click after it —
 * a drawer that only exists once results arrive gives candidates nothing to
 * aim at.
 */
export function ResultsDrawer({
  result,
  isSubmitting,
  open,
  onToggle,
}: ResultsDrawerProps) {
  return (
    <Collapsible
      open={open}
      onOpenChange={() => onToggle()}
      data-testid="results-drawer"
      className="flex max-h-[min(280px,45%)] shrink-0 flex-col overflow-hidden border-t bg-background"
    >
      <CollapsibleTrigger className="flex h-9 shrink-0 items-center gap-2 px-4 text-xs text-muted-foreground transition-colors hover:bg-muted/40 hover:text-foreground">
        {open ? (
          <ChevronDown className="size-3.5 shrink-0" />
        ) : (
          <ChevronUp className="size-3.5 shrink-0" />
        )}
        <span className="font-medium text-foreground">Test Results</span>
        <ResultsSummary result={result} isSubmitting={isSubmitting} />
      </CollapsibleTrigger>

      <CollapsibleContent className="min-h-0 flex-1 overflow-hidden">
        <ResultsPanel result={result} isSubmitting={isSubmitting} />
      </CollapsibleContent>
    </Collapsible>
  )
}

/**
 * The at-a-glance status shown in the header bar, beside "Test Results".
 *
 * This is what a candidate reads with the drawer shut, so it has to carry the
 * outcome on its own.
 */
function ResultsSummary(props: {
  result: SubmissionResult | null
  isSubmitting: boolean
}): ReactNode {
  const { result, isSubmitting } = props

  if (isSubmitting) {
    return <span className="text-muted-foreground">Running tests…</span>
  }

  if (!result) {
    return null
  }

  const passed = result.cases.filter((testCase) => testCase.passed).length
  const total = result.cases.length

  return (
    <span
      className={cn('font-medium', result.passed ? 'text-pass' : 'text-fail')}
    >
      {result.passed
        ? `All ${total} tests passed`
        : `${passed} / ${total} tests passed`}
    </span>
  )
}
