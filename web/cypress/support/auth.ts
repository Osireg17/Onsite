import { setupClerkTestingToken } from '@clerk/testing/cypress'
import { completeTestSignInSecondFactor } from '../../src/lib/clerk-test-auth'

/**
 * Shared sign-in for the e2e suite.
 *
 * Drives Clerk's client API directly rather than using cy.clerkSignIn, for one
 * reason: that helper handles first factors only — its own types say
 * "Multi-factor is not supported" — and this instance requires MFA. With MFA
 * on, cy.clerkSignIn stops at `needs_second_factor` WITHOUT throwing and never
 * sets a session, so the failure lands far from its cause: the app renders
 * <Show when="signed-out">, RedirectToSignIn navigates to the hosted Account Portal, and
 * the failing assertion is an API request that never happened on a protected
 * route.
 *
 * Completing the second factor needs no mailbox because the test user's
 * identifier is a Clerk test identifier. Any address carrying the
 * `+clerk_test` subaddress (and any +1XXX555-01XX phone number) skips real
 * delivery and verifies against a fixed code.
 *
 * The user must still EXIST — this signs in, it never signs up. Create it once
 * in the Clerk dashboard with password authentication enabled.
 *
 * @see https://clerk.com/docs/guides/development/testing/test-emails-and-phones
 */

interface TestCredentials {
  test_user: string
  test_password: string
}

/** Fixed verification code that every Clerk test identifier accepts. */
const TEST_VERIFICATION_CODE = '424242'

/**
 * Signs in the shared test user and activates the session.
 *
 * Call after a `cy.visit` to an unprotected page — Clerk has to be loaded on
 * the current page before its client API exists.
 */
export function signInTestUser(): void {
  // Bypasses Clerk's bot protection. cy.clerkSignIn does this internally; since
  // we drive the client API ourselves, we have to ask for it explicitly.
  setupClerkTestingToken()
  cy.clerkLoaded()

  // cy.env, not Cypress.env, which is deprecated as of Cypress 15. It is a
  // Chainable, so credentials only exist inside this callback.
  cy.env<TestCredentials>(['test_user', 'test_password']).then((creds) => {
    if (!creds.test_user || !creds.test_password) {
      throw new Error(
        'Missing Cypress env test_user / test_password.\n' +
          'Copy cypress.env.json.example to cypress.env.json and fill it in with a\n' +
          'Clerk user that exists and has password authentication enabled.',
      )
    }

    cy.window().then(async (win) => {
      // cy.clerkLoaded() above guarantees this, but Clerk's types don't know it.
      const client = win.Clerk.client
      if (!client) {
        throw new Error('Clerk loaded without a client — cannot sign in.')
      }

      let signIn = await client.signIn.create({
        identifier: creds.test_user,
        password: creds.test_password,
      })

      signIn = await completeTestSignInSecondFactor(
        signIn,
        TEST_VERIFICATION_CODE,
      )

      if (signIn.status !== 'complete') {
        throw new Error(
          `Clerk sign-in ended at status "${signIn.status}" instead of ` +
            '"complete", so no session was created.',
        )
      }

      await win.Clerk.setActive({ session: signIn.createdSessionId })
    })
  })
}
