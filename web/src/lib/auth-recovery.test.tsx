import { useEffect } from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useQueryClient } from '@tanstack/react-query'
import type { QueryClient } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useProblem, useRunTests } from './queries/problems'
import { parseUUID } from './uuid'
import { AuthRecoveryProvider } from './auth-recovery'

const { mockUserId, mockSignOut, mockGetToken } = vi.hoisted(() => ({
  mockUserId: { current: 'user-1' },
  mockSignOut: vi.fn(),
  mockGetToken: vi.fn(),
}))

vi.mock('@clerk/react', () => ({
  useAuth: () => ({ userId: mockUserId.current, getToken: mockGetToken }),
  useClerk: () => ({ signOut: mockSignOut }),
}))

const problemId = parseUUID('550e8400-e29b-41d4-a716-446655440000')!

function ProblemProbe() {
  useProblem(problemId)
  return <p>Loading problem</p>
}

function RunProbe() {
  const { mutate } = useRunTests()
  return (
    <button
      type="button"
      onClick={() =>
        mutate({
          problem_id: problemId,
          files: [{ path: 'main.py', content: 'pass' }],
        })
      }
    >
      Run Tests
    </button>
  )
}

describe('authentication recovery', () => {
  beforeEach(() => {
    mockUserId.current = 'user-1'
    mockSignOut.mockReset()
    mockGetToken.mockReset()
    mockGetToken.mockResolvedValue('expired-token')
    mockSignOut.mockImplementation(() => new Promise<void>(() => {}))
    vi.stubEnv('VITE_API_BASE_URL', '/api')
  })

  afterEach(() => {
    vi.unstubAllEnvs()
    vi.unstubAllGlobals()
  })

  it('routes a 401 to sign-in after one request', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ title: 'Unauthorized', status: 401 }), {
        status: 401,
        headers: { 'Content-Type': 'application/problem+json' },
      }),
    )
    vi.stubGlobal('fetch', fetchMock)

    render(
      <AuthRecoveryProvider>
        <ProblemProbe />
      </AuthRecoveryProvider>,
    )

    await waitFor(() => expect(mockSignOut).toHaveBeenCalledOnce())
    expect(fetchMock).toHaveBeenCalledOnce()
    expect(mockSignOut).toHaveBeenCalledWith({
      redirectUrl: `/sign-in?redirect_url=${encodeURIComponent(window.location.href)}`,
    })
    expect(
      screen.getByRole('heading', { name: 'Session expired' }),
    ).toBeInTheDocument()
    expect(screen.queryByText('Something went wrong')).not.toBeInTheDocument()
  })

  it('recovers from a 401 on a mutation too', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ title: 'Unauthorized', status: 401 }), {
        status: 401,
        headers: { 'Content-Type': 'application/problem+json' },
      }),
    )
    vi.stubGlobal('fetch', fetchMock)

    render(
      <AuthRecoveryProvider>
        <RunProbe />
      </AuthRecoveryProvider>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Run Tests' }))

    await waitFor(() => expect(mockSignOut).toHaveBeenCalledOnce())
    expect(fetchMock).toHaveBeenCalledOnce()
    expect(
      screen.getByRole('heading', { name: 'Session expired' }),
    ).toBeInTheDocument()
  })

  it('gives a different user a fresh query cache', () => {
    const clients: QueryClient[] = []
    function ClientProbe() {
      const client = useQueryClient()
      useEffect(() => {
        clients.push(client)
      }, [client])
      return null
    }

    const { rerender } = render(
      <AuthRecoveryProvider>
        <ClientProbe />
      </AuthRecoveryProvider>,
    )
    clients[0].setQueryData(['private'], 'user-1 data')

    mockUserId.current = 'user-2'
    rerender(
      <AuthRecoveryProvider>
        <ClientProbe />
      </AuthRecoveryProvider>,
    )

    expect(clients).toHaveLength(2)
    expect(clients[1]).not.toBe(clients[0])
    expect(clients[0].getQueryData(['private'])).toBeUndefined()
    expect(clients[1].getQueryData(['private'])).toBeUndefined()
  })
})
