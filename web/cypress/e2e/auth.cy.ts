// Uses Clerk's test-mode fictitious phone number (+1 555 555-01XX range) and
// its programmatic cy.clerkSignIn helper rather than clicking through the
// <SignIn>/<SignUp> widget: Clerk's internal widget markup isn't a documented
// stable contract, so scripting selectors against it would be fragile.
// See https://clerk.com/docs/guides/development/testing/cypress/custom-commands
const TEST_PHONE_NUMBER = '+15555550100'

describe('Clerk auth on /problems', () => {
  it('redirects unauthenticated visitors to /sign-in', () => {
    cy.visit('/problems')
    cy.url().should('include', '/sign-in')
  })

  it('lets a signed-in user load /problems with an authenticated request', () => {
    cy.visit('/')
    cy.clerkSignIn({ strategy: 'phone_code', identifier: TEST_PHONE_NUMBER })

    cy.intercept('/api/problems*').as('listProblems')
    cy.visit('/problems')

    cy.wait('@listProblems').then((interception) => {
      expect(interception.request.headers.authorization).to.match(/^Bearer .+/)
      expect(interception.response?.statusCode).to.eq(200)
    })

    cy.url().should('include', '/problems')
  })
})
