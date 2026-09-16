import { signInTestUser } from '../support/auth'

const hasBackend = Cypress.expose('hasBackend') as boolean

const itWithBackend = hasBackend ? it : it.skip

describe('Clerk auth on /problems', () => {
  it('redirects unauthenticated visitors to /sign-in', () => {
    cy.visit('/problems')
    cy.url().should('include', '/sign-in')
  })

  /**
   * Tests that assert on a real backend response. Reported as pending rather
   * than silently dropped, so a skipped run is visible in the CI summary.
   */
  itWithBackend(
    'lets a signed-in user load /problems with an authenticated request',
    () => {
      cy.visit('/')
      signInTestUser()

      cy.intercept('/api/problems*').as('listProblems')
      cy.visit('/problems')

      cy.wait('@listProblems').then((interception) => {
        expect(interception.request.headers.authorization).to.match(
          /^Bearer .+/,
        )
        expect(interception.response?.statusCode).to.eq(200)
      })

      cy.url().should('include', '/problems')
    },
  )
})
