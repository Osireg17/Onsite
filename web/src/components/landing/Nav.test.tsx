import { afterEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import { renderWithRouter } from '@/test-utils'
import { Nav } from './Nav'

// Clerk's <Show> only renders auth-gated content once the Clerk client has
// loaded, which never happens against test-utils' fake publishable key (no
// real Clerk backend to talk to) — so unit tests mock the module directly
// rather than relying on a real ClerkProvider to resolve auth state.
const { mockSignedIn } = vi.hoisted(() => ({
  mockSignedIn: { current: false },
}))

vi.mock('@clerk/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clerk/react')>()),
  Show: ({ children, when }: { children: React.ReactNode; when: string }) =>
    when === (mockSignedIn.current ? 'signed-in' : 'signed-out')
      ? children
      : null,
  UserButton: ({
    userProfileMode,
    userProfileUrl,
  }: {
    userProfileMode?: string
    userProfileUrl?: string
  }) => (
    <button
      type="button"
      data-profile-mode={userProfileMode}
      data-profile-url={userProfileUrl}
    >
      Account
    </button>
  ),
}))

describe('Nav', () => {
  afterEach(() => {
    mockSignedIn.current = false
    document.documentElement.classList.remove('dark')
    localStorage.clear()
  })

  it('renders the Onsite wordmark', async () => {
    await renderWithRouter(<Nav />)
    expect(screen.getAllByText('Onsite')[0]).toBeInTheDocument()
  })

  it('toggles dark mode, updating the document class and the button label', async () => {
    await renderWithRouter(<Nav />)
    const toggle = screen.getAllByRole('button', {
      name: 'Switch to dark mode',
    })[0]
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    fireEvent.click(toggle)

    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(
      screen.getAllByRole('button', { name: 'Switch to light mode' })[0],
    ).toBeInTheDocument()
  })

  describe('signed out', () => {
    it('renders the marketing nav links', async () => {
      await renderWithRouter(<Nav />)
      expect(
        screen.getAllByRole('link', { name: 'How it works' })[0],
      ).toBeInTheDocument()
    })

    it('hides the report-a-bug button', async () => {
      await renderWithRouter(<Nav />)
      expect(
        screen.queryByRole('button', { name: 'Report a bug' }),
      ).not.toBeInTheDocument()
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

    it('offers the report-a-bug button only when signed in', async () => {
      mockSignedIn.current = true
      await renderWithRouter(<Nav />)
      expect(
        screen.getByRole('button', { name: 'Report a bug' }),
      ).toBeInTheDocument()
    })

    it('routes the user button and renders a link to problems', async () => {
      mockSignedIn.current = true
      await renderWithRouter(<Nav />)
      const accountButton = screen.getAllByRole('button', {
        name: 'Account',
      })[0]
      expect(accountButton).toHaveAttribute('data-profile-mode', 'navigation')
      expect(accountButton).toHaveAttribute('data-profile-url', '/profile')
      expect(
        screen.getAllByRole('link', { name: 'Problems' })[0],
      ).toBeInTheDocument()
    })
  })
})
