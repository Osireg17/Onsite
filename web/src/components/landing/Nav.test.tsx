import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithRouter } from '@/test-utils'
import { Nav } from './Nav'

// Clerk's <SignedIn>/<SignedOut> only render once the Clerk client has
// loaded, which never happens against test-utils' fake publishable key (no
// real Clerk backend to talk to) — so unit tests mock the module directly
// rather than relying on a real ClerkProvider to resolve auth state.
const { mockSignedIn } = vi.hoisted(() => ({
  mockSignedIn: { current: false },
}))

vi.mock('@clerk/clerk-react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clerk/clerk-react')>()),
  SignedIn: ({ children }: { children: React.ReactNode }) =>
    mockSignedIn.current ? children : null,
  SignedOut: ({ children }: { children: React.ReactNode }) =>
    mockSignedIn.current ? null : children,
  UserButton: () => <button type="button">Account</button>,
}))

describe('Nav', () => {
  afterEach(() => {
    mockSignedIn.current = false
  })

  it('renders the Onsite wordmark', async () => {
    await renderWithRouter(<Nav />)
    expect(screen.getAllByText('Onsite')[0]).toBeInTheDocument()
  })

  describe('signed out', () => {
    it('renders the marketing nav links', async () => {
      await renderWithRouter(<Nav />)
      expect(
        screen.getAllByRole('link', { name: 'How it works' })[0],
      ).toBeInTheDocument()
    })

    it('renders the Start practicing CTA', async () => {
      await renderWithRouter(<Nav />)
      expect(
        screen.getAllByRole('button', { name: 'Start practicing' })[0],
      ).toBeInTheDocument()
    })
  })

  describe('signed in', () => {
    it('hides marketing links and sign-in/sign-up CTAs', async () => {
      mockSignedIn.current = true
      await renderWithRouter(<Nav />)
      expect(
        screen.queryByRole('link', { name: 'How it works' }),
      ).not.toBeInTheDocument()
      expect(
        screen.queryByRole('button', { name: 'Start practicing' }),
      ).not.toBeInTheDocument()
    })

    it('renders the user button and a link to problems', async () => {
      mockSignedIn.current = true
      await renderWithRouter(<Nav />)
      expect(
        screen.getAllByRole('button', { name: 'Account' })[0],
      ).toBeInTheDocument()
      expect(
        screen.getAllByRole('link', { name: 'Problems' })[0],
      ).toBeInTheDocument()
    })
  })
})
