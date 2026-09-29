import {
  Pagination,
  PaginationContent,
  PaginationItem,
  PaginationNext,
  PaginationPrevious,
} from '@/components/ui/pagination'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { ADMIN_PAGE_SIZE_OPTIONS } from '@/lib/queries/admin'

type AdminPaginationProps = {
  label: string
  page: number
  total: number
  pageSize: number
  busy?: boolean
  onPageChange: (page: number) => void
  onPageSizeChange: (pageSize: number) => void
}

export function AdminPagination({
  label,
  page,
  total,
  pageSize,
  busy = false,
  onPageChange,
  onPageSizeChange,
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
        <PaginationItem className="flex items-center gap-4 text-sm text-muted-foreground">
          <span>
            Page {page} of {totalPages}
          </span>
          <label className="flex items-center gap-2">
            Per page
            <NativeSelect
              aria-label={`${label} per page`}
              value={pageSize}
              onChange={(event) => onPageSizeChange(Number(event.target.value))}
            >
              {ADMIN_PAGE_SIZE_OPTIONS.map((size) => (
                <NativeSelectOption key={size} value={size}>
                  {size}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </label>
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
