import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderWithRouter } from '@/test-utils'
import { Footer } from './Footer'

describe('Footer', () => {
  it('renders the Onsite wordmark', async () => {
    await renderWithRouter(<Footer />)
    expect(screen.getAllByText('Onsite')[0]).toBeInTheDocument()
  })

  it('renders the beta badge', async () => {
    await renderWithRouter(<Footer />)
    expect(screen.getAllByText('Free while in beta')[0]).toBeInTheDocument()
  })

  it('renders the nav links', async () => {
    await renderWithRouter(<Footer />)
    expect(
      screen.getAllByRole('link', { name: 'How it works' })[0],
    ).toBeInTheDocument()
  })
})
