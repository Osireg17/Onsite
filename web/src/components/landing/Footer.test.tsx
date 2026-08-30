import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Footer } from './Footer'

describe('Footer', () => {
  it('renders the Onsite wordmark', () => {
    render(<Footer />)
    expect(screen.getAllByText('Onsite')[0]).toBeInTheDocument()
  })

  it('renders the beta badge', () => {
    render(<Footer />)
    expect(screen.getAllByText('Free while in beta')[0]).toBeInTheDocument()
  })

  it('renders the nav links', () => {
    render(<Footer />)
    expect(
      screen.getAllByRole('link', { name: 'Problems' })[0],
    ).toBeInTheDocument()
    expect(
      screen.getAllByRole('link', { name: 'About' })[0],
    ).toBeInTheDocument()
  })
})
