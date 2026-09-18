import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

configure({ reactStrictMode: false })

afterEach(cleanup)

// jsdom doesn't implement scrollTo — stub it out for tests
window.scrollTo = vi.fn()

class ResizeObserverStub implements ResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver = ResizeObserverStub

// jsdom doesn't implement the Web Animations API. Base UI's ScrollArea
// viewport calls getAnimations() on a timer to settle scrollbar transitions,
// which throws outside any test's call stack and surfaces as an unhandled
// error rather than a failure.
if (!Element.prototype.getAnimations) {
  Element.prototype.getAnimations = () => []
}
