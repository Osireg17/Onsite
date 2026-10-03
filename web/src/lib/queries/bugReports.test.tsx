import * as React from 'react'
import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useReportBug } from './bugReports'

const client = { POST: vi.fn() }
vi.mock('@/lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/api')>()),
  useApiClient: () => client,
}))

function wrapper({ children }: { children: React.ReactNode }) {
  const queryClient = new QueryClient({
    defaultOptions: { mutations: { retry: false } },
  })
  return (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  )
}

beforeEach(() => client.POST.mockReset())

describe('useReportBug', () => {
  it('posts the fields and image as multipart form data', async () => {
    client.POST.mockResolvedValue({
      data: { id: 'x' },
      response: new Response(),
    })
    const image = new File(['png'], 'shot.png', { type: 'image/png' })
    const { result } = renderHook(() => useReportBug(), { wrapper })

    result.current.mutate({ title: 'Crash', message: 'It hangs', image })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))

    const [path, options] = client.POST.mock.calls[0]
    expect(path).toBe('/bug-reports')
    const form = options.bodySerializer(options.body) as FormData
    expect(form.get('title')).toBe('Crash')
    expect(form.get('message')).toBe('It hangs')
    expect((form.get('image') as File).name).toBe('shot.png')
  })

  it('omits the image field when none is attached', async () => {
    client.POST.mockResolvedValue({
      data: { id: 'x' },
      response: new Response(),
    })
    const { result } = renderHook(() => useReportBug(), { wrapper })

    result.current.mutate({ title: 'Crash', message: 'It hangs' })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))

    const form = client.POST.mock.calls[0][1].bodySerializer() as FormData
    expect(form.has('image')).toBe(false)
  })

  it('surfaces the server error message', async () => {
    client.POST.mockResolvedValue({
      error: { title: 'Too Many Requests', status: 429, detail: 'slow down' },
      response: new Response(null, { status: 429 }),
    })
    const { result } = renderHook(() => useReportBug(), { wrapper })

    result.current.mutate({ title: 't', message: 'm' })
    await waitFor(() => expect(result.current.isError).toBe(true))

    expect(result.current.error?.message).toBe('slow down')
  })
})
