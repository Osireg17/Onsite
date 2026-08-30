import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { CodePreviewCard } from './CodePreviewCard'

describe('CodePreviewCard', () => {
  it('renders the filename', () => {
    render(<CodePreviewCard />)
    expect(screen.getAllByText('pricing.py')[0]).toBeInTheDocument()
  })

  it('renders the passing tests badge', () => {
    render(<CodePreviewCard />)
    expect(screen.getAllByText(/3 of 3 tests passed/)[0]).toBeInTheDocument()
  })

  it('renders all five line numbers', () => {
    render(<CodePreviewCard />)
    ;[1, 2, 3, 4, 5].forEach((n) => {
      expect(screen.getAllByText(String(n))[0]).toBeInTheDocument()
    })
  })

  it('renders the function name in the code', () => {
    render(<CodePreviewCard />)
    expect(screen.getAllByText('apply_discount')[0]).toBeInTheDocument()
  })
})
