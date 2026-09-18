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
  expose: { hasBackend: !process.env.CI },
  e2e: {
    baseUrl: 'http://localhost:5173',
    setupNodeEvents(on, config) {
      config.expose = {
        ...config.expose,
        hasTestUser: Boolean(config.env.test_user && config.env.test_password),
      }

      for (const key of ['CLERK_PUBLISHABLE_KEY', 'CLERK_SECRET_KEY']) {
        if (!process.env[key]) {
          throw new Error(
            `${key} is not set. Locally it is read from ${ENV_FILE}; in CI it ` +
              `comes from the repository secret of the same name, wired up in ` +
              `.github/workflows/ci.yml.`,
          )
        }
      }

      return clerkSetup({ config })
    },
  },
})
