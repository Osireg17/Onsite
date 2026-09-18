import { signInTestUser } from '../support/auth'

const hasBackend = Cypress.expose('hasBackend') as boolean
const hasTestUser = Cypress.expose('hasTestUser') as boolean

const itWithBackend = hasBackend && hasTestUser ? it : it.skip
const itWithTestUser = hasTestUser ? it : it.skip

function visitSignedOut(path: string) {
  // Clerk's cross-origin client cookie can survive between spec files, so a
  // signed-out assertion must establish its own authentication state.
  cy.visit('/')
  cy.clerkSignOut()
  cy.visit(path)
}

describe('Clerk auth on /problems', () => {
  it('redirects unauthenticated visitors to /sign-in', () => {
    visitSignedOut('/problems')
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

describe('Clerk auth on /profile', () => {
  it('redirects unauthenticated visitors to /sign-in', () => {
    visitSignedOut('/profile')
    cy.url().should('include', '/sign-in')
  })

  itWithTestUser(
    'lets a signed-in user load their profile and navigate from the avatar',
    () => {
      cy.visit('/')
      signInTestUser()

      cy.get('.cl-userButtonTrigger').click()
      cy.contains('button', /manage account/i).click()

      cy.url().should('include', '/profile')
      cy.contains('h1', 'Your profile').should('be.visible')
    },
  )
})
