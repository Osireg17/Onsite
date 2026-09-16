import { existsSync } from 'node:fs'
import { resolve } from 'node:path'
import { defineConfig } from 'cypress'
import { clerkSetup } from '@clerk/testing/cypress'

const ENV_FILE = resolve(process.cwd(), '../.env.dev')
if (existsSync(ENV_FILE)) {
  process.loadEnvFile(ENV_FILE)
}

export default defineConfig({
  allowCypressEnv: true,
  e2e: {
    baseUrl: 'http://localhost:5173',
    setupNodeEvents(on, config) {
      for (const key of ['CLERK_PUBLISHABLE_KEY', 'CLERK_SECRET_KEY']) {
        if (!process.env[key]) {
          throw new Error(
            `${key} is not set. It is read from ${ENV_FILE}; add it there, or ` +
              `export it before running the e2e suite.`,
          )
        }
      }

      return clerkSetup({ config })
    },
  },
})
