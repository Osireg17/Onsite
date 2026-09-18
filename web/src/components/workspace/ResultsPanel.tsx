import { cn } from '@/lib/utils'
import type { SubmissionResult, TestCaseResult } from '@/lib/types'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Spinner } from '@/components/ui/spinner'
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from '@/components/ui/accordion'

interface ResultsPanelProps {
  result: SubmissionResult | null
  isSubmitting: boolean
}

export function ResultsPanel({ result, isSubmitting }: ResultsPanelProps) {
  if (isSubmitting) {
    return (
      <div
        className="flex h-full items-center justify-center gap-2 text-muted-foreground"
        role="status"
      >
        <Spinner aria-hidden="true" role="presentation" />
        <span className="text-sm">Running tests…</span>
      </div>
    )
  }

  if (!result) {
    return (
      <div className="flex h-full items-center justify-center px-6 text-center">
        <span className="text-sm text-muted-foreground">
          Run your code to see results
        </span>
      </div>
    )
  }

  const passed = result.cases.filter((c) => c.passed).length
  const total = result.cases.length

  return (
    <div className="flex h-full flex-col overflow-hidden">
      {/* Summary banner */}
      <div
        className={cn(
          'shrink-0 border-b px-4 py-3 text-sm font-medium',
          result.passed ? 'bg-pass/10 text-pass' : 'bg-fail/10 text-fail',
        )}
      >
        {result.passed
          ? `All ${total} tests passed`
          : `${passed} / ${total} tests passed`}
      </div>

      {/* Per-test rows. `multiple` so a candidate can compare two tracebacks
          side by side rather than losing the first when opening the second. */}
      <ScrollArea
        className="min-h-0 flex-1"
        viewportProps={{ 'data-testid': 'results-list' }}
      >
        <Accordion multiple className="divide-y">
          {result.cases.map((c) => (
            <TestRow key={c.test_id} testCase={c} />
          ))}
        </Accordion>
      </ScrollArea>
    </div>
  )
}

const ROW_CLASSES =
  'flex w-full items-center gap-2 px-4 py-2.5 text-left text-xs'

/**
 * One test's row. A case with no captured traceback has nothing to reveal, so
 * it renders as a static row with no trigger and no chevron — an accordion
 * item that expands to an empty box is worse than a plain line.
 */
function TestRow({ testCase }: { testCase: TestCaseResult }) {
  const label = (
    <>
      {/* Pass/fail indicator */}
      <span
        className={cn(
          'size-2 shrink-0 rounded-full',
          testCase.passed ? 'bg-pass' : 'bg-fail',
        )}
      />
      <span className="flex-1 truncate font-mono text-foreground/80">
        {testCase.name || testCase.test_id}
      </span>
    </>
  )

  if (!testCase.message) {
    return (
      <AccordionItem value={testCase.test_id} className="border-b-0">
        <div className={ROW_CLASSES}>{label}</div>
      </AccordionItem>
    )
  }

  return (
    <AccordionItem value={testCase.test_id} className="border-b-0">
      <AccordionTrigger
        className={cn(
          ROW_CLASSES,
          'rounded-none font-normal transition-colors hover:bg-muted/40 hover:no-underline',
        )}
      >
        {label}
      </AccordionTrigger>
      <AccordionContent className="h-auto p-0">
        {/* Traceback */}
        <pre className="overflow-x-auto whitespace-pre-wrap break-all bg-muted/30 px-4 py-3 font-mono text-[11px] text-fail/90">
          {testCase.message}
        </pre>
      </AccordionContent>
    </AccordionItem>
  )
}
