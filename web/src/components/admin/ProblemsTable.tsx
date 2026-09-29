import { Badge } from '@/components/ui/badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { AdminProblem } from '@/lib/queries/admin'
import { getDomainLabel, getTaskTypeLabels } from '@/lib/problems'
import { formatAbsoluteTime } from '@/lib/time'

export function ProblemsTable({ problems }: { problems: AdminProblem[] }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Title</TableHead>
          <TableHead>Domain</TableHead>
          <TableHead>Task types</TableHead>
          <TableHead>Difficulty</TableHead>
          <TableHead>Created</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {problems.map((problem) => (
          <TableRow key={problem.id}>
            <TableCell className="font-medium">{problem.title}</TableCell>
            <TableCell>{getDomainLabel(problem.domain)}</TableCell>
            <TableCell>
              <div className="flex flex-wrap gap-1">
                {getTaskTypeLabels(problem.task_types).map((label) => (
                  <Badge key={label} variant="outline">
                    {label}
                  </Badge>
                ))}
              </div>
            </TableCell>
            <TableCell className="capitalize">{problem.difficulty}</TableCell>
            <TableCell>{formatAbsoluteTime(problem.created_at)}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
