import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

configure({ reactStrictMode: false })

afterEach(cleanup)

// Node 24 exposes a partial localStorage global when no storage file is set.
// Replace it with a standards-shaped in-memory implementation for jsdom tests.
const localStorageData = new Map<string, string>()
const localStorageStub: Storage = {
  clear: () => localStorageData.clear(),
  getItem: (key) => localStorageData.get(key) ?? null,
  key: (index) => Array.from(localStorageData.keys())[index] ?? null,
  get length() {
    return localStorageData.size
  },
  removeItem: (key) => localStorageData.delete(key),
  setItem: (key, value) => localStorageData.set(key, String(value)),
}
Object.defineProperty(globalThis, 'localStorage', {
  configurable: true,
  value: localStorageStub,
})
Object.defineProperty(window, 'localStorage', {
  configurable: true,
  value: localStorageStub,
})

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

// jsdom doesn't implement PointerEvent. Base UI forwards a switch/checkbox
// click to its hidden input by constructing one, so without this a click on
// a Switch throws and the change handler never fires.
if (typeof window.PointerEvent === 'undefined') {
  class PointerEventStub extends MouseEvent {
    readonly pointerId: number
    readonly pointerType: string

    constructor(type: string, params: PointerEventInit = {}) {
      super(type, params)
      this.pointerId = params.pointerId ?? 0
      this.pointerType = params.pointerType ?? ''
    }
  }
  window.PointerEvent = PointerEventStub as unknown as typeof PointerEvent
}
