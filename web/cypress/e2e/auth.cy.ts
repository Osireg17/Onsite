import { signInTestUser } from '../support/auth'

describe('Clerk auth on /problems', () => {
  it('redirects unauthenticated visitors to /sign-in', () => {
    cy.visit('/problems')
    cy.url().should('include', '/sign-in')
  })

  it('lets a signed-in user load /problems with an authenticated request', () => {
    cy.visit('/')
    signInTestUser()

    cy.intercept('/api/problems*').as('listProblems')
    cy.visit('/problems')

    cy.wait('@listProblems').then((interception) => {
      expect(interception.request.headers.authorization).to.match(/^Bearer .+/)
      expect(interception.response?.statusCode).to.eq(200)
    })

    cy.url().should('include', '/problems')
  })
})
