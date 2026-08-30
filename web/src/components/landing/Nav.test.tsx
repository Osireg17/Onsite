import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderWithRouter } from '@/test-utils'
import { Nav } from './Nav'

describe('Nav', () => {
  it('renders the Onsite wordmark', async () => {
    await renderWithRouter(<Nav />)
    expect(screen.getAllByText('Onsite')[0]).toBeInTheDocument()
  })

  it('renders all nav links', async () => {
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
