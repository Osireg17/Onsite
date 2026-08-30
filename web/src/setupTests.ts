import '@testing-library/jest-dom/vitest'
import { configure } from '@testing-library/react'
import { vi } from 'vitest'

configure({ reactStrictMode: false })

// jsdom doesn't implement scrollTo — stub it out for tests
window.scrollTo = vi.fn()
