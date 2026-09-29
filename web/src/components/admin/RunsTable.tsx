import { Badge } from '@/components/ui/badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { AdminRun } from '@/lib/queries/admin'
import { getDomainLabel, getTaskTypeLabels } from '@/lib/problems'
import { formatAbsoluteTime } from '@/lib/time'

const STATUS_VARIANT: Record<
  AdminRun['status'],
  'default' | 'secondary' | 'destructive' | 'outline'
> = {
  queued: 'outline',
  running: 'secondary',
  succeeded: 'default',
  rejected: 'destructive',
  failed: 'destructive',
}

// Why a run did not produce a problem: a hard failure, or the QA gate's reasons.
function outcomeDetail(run: AdminRun): string {
  return run.failure ?? run.qa_reasons.join('; ')
}

export function RunsTable({ runs }: { runs: AdminRun[] }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Status</TableHead>
          <TableHead>Domain</TableHead>
          <TableHead>Task types</TableHead>
          <TableHead>Difficulty</TableHead>
          <TableHead>Started</TableHead>
          <TableHead>Details</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {runs.map((run) => {
          const detail = outcomeDetail(run)

          return (
            <TableRow key={run.id}>
              <TableCell>
                <Badge variant={STATUS_VARIANT[run.status]}>{run.status}</Badge>
              </TableCell>
              <TableCell>
                {run.domain ? getDomainLabel(run.domain) : '—'}
              </TableCell>
              <TableCell>
                {run.task_types
                  ? getTaskTypeLabels(run.task_types).join(', ')
                  : '—'}
              </TableCell>
              <TableCell className="capitalize">
                {run.difficulty ?? '—'}
              </TableCell>
              <TableCell>
                {formatAbsoluteTime(run.started_at ?? run.created_at)}
              </TableCell>
              <TableCell className="max-w-xs truncate" title={detail}>
                {detail || '—'}
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}
