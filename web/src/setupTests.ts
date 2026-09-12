import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

configure({ reactStrictMode: false })

// Vitest doesn't expose `afterEach` as a global (no `test.globals` in
// vite.config.ts), so Testing Library's auto-cleanup detection never fires —
// without this, each render stays mounted and a second <ClerkProvider/> in
// the same file throws "multiple ClerkProvider" errors.
afterEach(cleanup)

// jsdom doesn't implement scrollTo — stub it out for tests
window.scrollTo = vi.fn()
