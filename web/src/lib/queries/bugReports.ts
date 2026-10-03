import { useMutation } from '@tanstack/react-query'
import { unwrap, useApiClient } from '@/lib/api'

export type BugReportInput = {
  title: string
  message: string
  image?: File
}

function toFormData({ title, message, image }: BugReportInput) {
  const form = new FormData()
  form.append('title', title)
  form.append('message', message)
  if (image) form.append('image', image)
  return form
}

export function useReportBug() {
  const client = useApiClient()

  return useMutation({
    // The generated type for a multipart file is `string`, so the real fields
    // go through the serializer; openapi-fetch leaves Content-Type to the
    // browser for FormData so the boundary is set.
    mutationFn: async (input: BugReportInput) =>
      unwrap(
        await client.POST('/bug-reports', {
          body: { title: input.title, message: input.message },
          bodySerializer: () => toFormData(input),
        }),
      ),
  })
}
