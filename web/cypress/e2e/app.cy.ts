const TEST_PHONE_NUMBER = '+15555550100'

describe('Landing page', () => {
  beforeEach(() => {
    cy.visit('/')
  })

  describe('Nav', () => {
    it('shows the Onsite wordmark', () => {
      cy.contains('Onsite').should('be.visible')
    })

    it('shows nav links', () => {
      cy.contains('a', 'How it works').should('be.visible')
    })

    it('shows the Start practicing CTA', () => {
      cy.contains('button', 'Start practicing').should('be.visible')
    })
  })

  describe('Hero', () => {
    it('shows the main heading', () => {
      cy.contains(
        'h1',
        'Practice the interviews that actually look like your job',
      ).should('be.visible')
    })

    it('shows the eyebrow badge', () => {
      cy.contains('Codebase orientation interviews, made practiceable').should(
        'be.visible',
      )
    })

    it('shows the subheading', () => {
      cy.contains("Read a real codebase, fix what's broken").should(
        'be.visible',
      )
    })

    it('shows the Get started CTA', () => {
      cy.contains('button', 'Get started').should('be.visible')
    })
  })

  describe('Code preview card', () => {
    it('shows the filename and passing tests badge', () => {
      cy.contains('pricing.py').should('be.visible')
      cy.contains('3 of 3 tests passed').should('be.visible')
    })

    it('shows the function name in the code', () => {
      cy.contains('apply_discount').should('be.visible')
    })
  })

  describe('Feature cards', () => {
    it('shows all three card titles', () => {
      cy.contains('Real multi-file codebases').should('be.visible')
      cy.contains('Tests included, nothing hidden').should('be.visible')
      cy.contains('New problems every week').should('be.visible')
    })
  })

  describe('Footer', () => {
    it('shows the wordmark and beta badge', () => {
      cy.get('footer').within(() => {
        cy.contains('Onsite').should('be.visible')
        cy.contains('Free while in beta').should('be.visible')
      })
    })

    it('shows footer links', () => {
      cy.get('footer').within(() => {
        cy.contains('a', 'How it works').should('be.visible')
      })
    })
  })
})

describe('Application states', () => {
  it('shows an informational empty state for problems', () => {
    cy.visit('/')
    cy.clerkSignIn({ strategy: 'phone_code', identifier: TEST_PHONE_NUMBER })
    cy.intercept(
      { method: 'GET', pathname: '/api/problems' },
      {
        statusCode: 200,
        body: { data: [], total: 0, limit: 20, offset: 0 },
      },
    ).as('emptyProblems')

    cy.visit('/problems')
    cy.wait('@emptyProblems')

    cy.contains('h1', 'No problems yet').should('be.visible')
    cy.contains('New practice problems are being prepared').should('be.visible')
    cy.contains('button', 'Try again').should('not.exist')
  })

  it('shows the app shell on unknown routes and returns home', () => {
    cy.visit('/missing/nested', { failOnStatusCode: false })

    cy.contains('h1', 'Page not found').should('be.visible')
    cy.get('header').contains('Onsite').should('be.visible')
    cy.get('footer').contains('Onsite').should('be.visible')

    cy.contains('a', 'Go home').click()
    cy.location('pathname').should('eq', '/')
    cy.contains(
      'h1',
      'Practice the interviews that actually look like your job',
    ).should('be.visible')
  })
})
