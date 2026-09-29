import {
  Pagination,
  PaginationContent,
  PaginationItem,
  PaginationNext,
  PaginationPrevious,
} from '@/components/ui/pagination'

type AdminPaginationProps = {
  label: string
  page: number
  total: number
  pageSize: number
  busy?: boolean
  onPageChange: (page: number) => void
}

export function AdminPagination({
  label,
  page,
  total,
  pageSize,
  busy = false,
  onPageChange,
}: AdminPaginationProps) {
  const totalPages = Math.max(1, Math.ceil(total / pageSize))

  return (
    <Pagination aria-label={label} className="mt-4">
      <PaginationContent className="w-full justify-between gap-4">
        <PaginationItem>
          <PaginationPrevious
            disabled={page <= 1 || busy}
            onClick={() => onPageChange(page - 1)}
          />
        </PaginationItem>
        <PaginationItem className="text-sm text-muted-foreground">
          Page {page} of {totalPages}
        </PaginationItem>
        <PaginationItem>
          <PaginationNext
            disabled={page >= totalPages || busy}
            onClick={() => onPageChange(page + 1)}
          />
        </PaginationItem>
      </PaginationContent>
    </Pagination>
  )
}
