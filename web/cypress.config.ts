import { defineConfig } from 'cypress'
import { clerkSetup } from '@clerk/testing/cypress'

// clerkSetup() needs CLERK_PUBLISHABLE_KEY and CLERK_SECRET_KEY as plain
// process env vars (not the VITE_-prefixed browser ones) to fetch a Testing
// Token via Clerk's Backend API. Export both before `yarn e2e` — the secret
// key already exists in the repo root's .env.dev, gitignored, never commit it.
export default defineConfig({
  e2e: {
    baseUrl: 'http://localhost:5173',
    setupNodeEvents(on, config) {
      return clerkSetup({ config })
    },
  },
})
