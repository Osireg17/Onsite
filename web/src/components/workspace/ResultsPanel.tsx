import { useState } from 'react'
import { cn } from '@/lib/utils'
import type { SubmissionResult, TestCaseResult } from '@/lib/types'
import { ScrollArea } from '@/components/ui/scroll-area'

interface ResultsPanelProps {
  result: SubmissionResult | null
  isSubmitting: boolean
}

export function ResultsPanel({ result, isSubmitting }: ResultsPanelProps) {
  if (isSubmitting) {
    return (
      <div className="flex h-full items-center justify-center">
        <span className="text-sm text-muted-foreground">Running tests…</span>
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

      {/* Per-test rows */}
      <ScrollArea className="min-h-0 flex-1">
        <ul className="divide-y">
          {result.cases.map((c) => (
            <TestRow key={c.test_id} testCase={c} />
          ))}
        </ul>
      </ScrollArea>
    </div>
  )
}

function TestRow({ testCase }: { testCase: TestCaseResult }) {
  const [open, setOpen] = useState(false)

  return (
    <li>
      <button
        type="button"
        disabled={!testCase.message}
        onClick={() => setOpen((v) => !v)}
        className={cn(
          'flex w-full items-center gap-2 px-4 py-2.5 text-left text-xs transition-colors',
          testCase.message
            ? 'cursor-pointer hover:bg-muted/40'
            : 'cursor-default',
        )}
      >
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
        {testCase.message && (
          <span className="shrink-0 text-[10px] text-muted-foreground">
            {open ? '▲' : '▼'}
          </span>
        )}
      </button>

      {/* Traceback */}
      {open && testCase.message && (
        <pre className="overflow-x-auto whitespace-pre-wrap break-all bg-muted/30 px-4 py-3 font-mono text-[11px] text-fail/90">
          {testCase.message}
        </pre>
      )}
    </li>
  )
}
