import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { renderWithRouter } from '@/test-utils'
import { ReportBugDialog } from './ReportBugDialog'

const { mutate, toastAdd, state } = vi.hoisted(() => ({
  mutate: vi.fn(),
  toastAdd: vi.fn(),
  state: { isPending: false },
}))

vi.mock('@/lib/queries/bugReports', () => ({
  useReportBug: () => ({
    mutate,
    reset: vi.fn(),
    get isPending() {
      return state.isPending
    },
  }),
}))
vi.mock('@/components/ui/toast', () => ({ toast: { add: toastAdd } }))

async function openDialog() {
  await renderWithRouter(<ReportBugDialog />)
  fireEvent.click(screen.getByRole('button', { name: 'Report a bug' }))
  await screen.findByRole('dialog')
}

function fill(title: string, message: string) {
  fireEvent.change(screen.getByLabelText('Title'), { target: { value: title } })
  fireEvent.change(screen.getByLabelText('Description'), {
    target: { value: message },
  })
}

beforeEach(() => {
  mutate.mockReset()
  toastAdd.mockReset()
  state.isPending = false
  URL.createObjectURL = vi.fn(() => 'blob:preview')
  URL.revokeObjectURL = vi.fn()
})

describe('ReportBugDialog', () => {
  it('does not submit and shows errors when title and message are blank', async () => {
    await openDialog()
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))

    expect(mutate).not.toHaveBeenCalled()
    expect(screen.getByText('Add a short title.')).toBeInTheDocument()
    expect(screen.getByText('Describe what went wrong.')).toBeInTheDocument()
  })

  it('blocks an unsupported image type', async () => {
    await openDialog()
    fill('Crash', 'It hangs')
    const pdf = new File(['x'], 'doc.pdf', { type: 'application/pdf' })
    fireEvent.change(screen.getByLabelText('Screenshot (optional)'), {
      target: { files: [pdf] },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))

    expect(mutate).not.toHaveBeenCalled()
    expect(screen.getByText(/PNG, JPEG, GIF or WebP/)).toBeInTheDocument()
  })

  it('submits trimmed text with the chosen image and shows a preview', async () => {
    await openDialog()
    fill('  Crash  ', ' It hangs ')
    const png = new File(['x'], 'shot.png', { type: 'image/png' })
    fireEvent.change(screen.getByLabelText('Screenshot (optional)'), {
      target: { files: [png] },
    })
    expect(screen.getByAltText('Screenshot preview')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))

    expect(mutate).toHaveBeenCalledWith(
      { title: 'Crash', message: 'It hangs', image: png },
      expect.any(Object),
    )
  })

  it('revokes the preview URL when the dialog closes', async () => {
    await openDialog()
    fireEvent.change(screen.getByLabelText('Screenshot (optional)'), {
      target: { files: [new File(['x'], 's.png', { type: 'image/png' })] },
    })
    expect(URL.createObjectURL).toHaveBeenCalledTimes(1)

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    await waitFor(() =>
      expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:preview'),
    )
  })

  it('falls back to a generic message when a non-Error is thrown', async () => {
    mutate.mockImplementation((_input, opts) => opts.onError('boom'))
    await openDialog()
    fill('Crash', 'It hangs')
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))

    expect(toastAdd).toHaveBeenCalledWith(
      expect.objectContaining({
        type: 'error',
        description: 'Something went wrong. Please try again.',
      }),
    )
  })

  it('submits without an image', async () => {
    await openDialog()
    fill('Crash', 'It hangs')
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))

    expect(mutate.mock.calls[0][0].image).toBeUndefined()
  })

  it('closes and toasts on success', async () => {
    mutate.mockImplementation((_input, opts) => opts.onSuccess())
    await openDialog()
    fill('Crash', 'It hangs')
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))

    await waitFor(() =>
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument(),
    )
    expect(toastAdd).toHaveBeenCalledWith(
      expect.objectContaining({ type: 'success' }),
    )
  })

  it('stays open with the typed text and toasts the error on failure', async () => {
    mutate.mockImplementation((_input, opts) =>
      opts.onError(new Error('too many requests')),
    )
    await openDialog()
    fill('Crash', 'It hangs')
    fireEvent.click(screen.getByRole('button', { name: 'Send report' }))

    expect(screen.getByRole('dialog')).toBeInTheDocument()
    expect(screen.getByLabelText('Title')).toHaveValue('Crash')
    expect(screen.getByLabelText('Description')).toHaveValue('It hangs')
    expect(toastAdd).toHaveBeenCalledWith(
      expect.objectContaining({
        type: 'error',
        description: 'too many requests',
      }),
    )
  })

  it('disables sending while a request is in flight', async () => {
    state.isPending = true
    await openDialog()
    expect(screen.getByRole('button', { name: /Send report/ })).toBeDisabled()
  })
})
