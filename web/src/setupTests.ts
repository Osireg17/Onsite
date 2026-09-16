import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

configure({ reactStrictMode: false })


afterEach(cleanup)

// jsdom doesn't implement scrollTo — stub it out for tests
window.scrollTo = vi.fn()


class ResizeObserverStub implements ResizeObserver {
  observe() { }
  unobserve() { }
  disconnect() { }
}
globalThis.ResizeObserver = ResizeObserverStub
