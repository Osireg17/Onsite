import { signInTestUser } from '../support/auth'

const hasTestUser = Cypress.expose('hasTestUser') as boolean
const itWithTestUser = hasTestUser ? it : it.skip

const run = {
  id: '00000000-0000-0000-0000-0000000000a1',
  correlation_id: '00000000-0000-0000-0000-0000000000b1',
  status: 'failed',
  domain: 'social-media',
  task_types: 'bug-fix',
  difficulty: 'easy',
  failure: 'e2e generator failure',
  qa_reasons: [],
  qa_categories: [],
  created_at: '2026-09-14T00:00:00Z',
}

const problem = {
  id: '00000000-0000-0000-0000-0000000000c1',
  title: 'E2E Rate Limiter',
  domain: 'social-media',
  task_types: 'bug-fix+stub-completion',
  difficulty: 'easy',
  created_at: '2026-09-14T00:00:00Z',
}

// The admin API is stubbed rather than reached for real: the test user is not
// on the allowlist of any deployed admin service, and the specs need fixed
// data. Authorization itself is covered by the Go handler tests.
function stubAdmin(runs: Record<string, unknown>[] = [run]) {
  cy.intercept('GET', '**/admin-api/runs*', {
    data: runs,
    total: runs.length,
    limit: 10,
    offset: 0,
  }).as('listRuns')
  cy.intercept('GET', '**/admin-api/problems*', {
    data: [problem],
    total: 1,
    limit: 10,
    offset: 0,
  }).as('listProblems')
}

function visitAdminSignedIn() {
  cy.visit('/')
  signInTestUser()
  cy.visit('/admin')
}

describe('admin page', () => {
  it('shows the Clerk sign-in inline to a signed-out visitor', () => {
    cy.visit('/')
    cy.clerkSignOut()
    cy.visit('/admin')

    cy.url().should('include', '/admin')
    cy.get('.cl-signIn-root').should('be.visible')
  })

  itWithTestUser('shows the runs and problems tables to an admin', () => {
    stubAdmin()
    visitAdminSignedIn()

    cy.wait('@listRuns')
      .its('request.headers.authorization')
      .should('match', /^Bearer .+/)
    cy.contains('h1', 'Admin').should('be.visible')
    cy.contains('td', 'e2e generator failure').should('be.visible')
    cy.contains('td', 'E2E Rate Limiter').should('be.visible')
    cy.contains('button', 'Generate problems').should('be.enabled')
  })

  itWithTestUser('redirects a non-admin (403) back to /', () => {
    cy.intercept('GET', '**/admin-api/**', {
      statusCode: 403,
      headers: { 'content-type': 'application/problem+json' },
      body: { title: 'Forbidden', status: 403, detail: 'forbidden' },
    }).as('forbidden')
    visitAdminSignedIn()

    cy.wait('@forbidden')
    cy.location('pathname').should('eq', '/')
    cy.contains('h1', 'Admin').should('not.exist')
  })

  itWithTestUser('starts a generation run from the button', () => {
    stubAdmin()
    cy.intercept('POST', '**/admin-api/generate', {
      statusCode: 202,
      body: { id: run.id, status: 'queued' },
    }).as('generate')
    visitAdminSignedIn()

    cy.contains('button', 'Generate problems').click()

    cy.wait('@generate')
    // The runs list is refetched so the new run shows up.
    cy.wait('@listRuns')
  })

  itWithTestUser('disables Generate while a run is active', () => {
    stubAdmin([{ ...run, status: 'running', failure: undefined }])
    visitAdminSignedIn()

    cy.contains('button', 'Run in progress').should('be.disabled')
  })

  itWithTestUser('signs out from the admin page', () => {
    stubAdmin()
    visitAdminSignedIn()

    cy.contains('button', 'Sign out').click()

    cy.get('.cl-signIn-root').should('be.visible')
    cy.contains('h1', 'Admin').should('not.exist')
  })
})
