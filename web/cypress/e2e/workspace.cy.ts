import { signInTestUser } from '../support/auth'

type MonacoGlobal = {
  editor: {
    getEditors: () => {
      focus: () => void
      trigger: (source: string, handler: string, payload: unknown) => void
    }[]
  }
}

// Must be a canonical UUID: the route guard 404s anything else without
// fetching, so a non-UUID id means getProblem is never requested.
const PROBLEM_ID = '00000000-0000-0000-0000-0000000000e2'

const LONG_SPEC = [
  '# Logistics Service',
  '',
  ...Array.from({ length: 40 }, (_, i) =>
    [
      `## Requirement ${i + 1}`,
      '',
      '`Inventory.reserve(self, items: Mapping[str, int]) -> None`',
      '',
      'Reserves every requested SKU quantity. If any SKU lacks stock this',
      'raises `InsufficientStockError` and reserves none of the quantities.',
      '',
    ].join('\n'),
  ),
].join('\n')

const SHORT_STARTER = [
  'class Inventory:',
  '    def __init__(self, initial_stock):',
  '        raise NotImplementedError',
  '',
  '    def reserve(self, items):',
  '        raise NotImplementedError',
  '',
].join('\n')

const problem = {
  id: PROBLEM_ID,
  domain: 'logistics',
  task_types: 'stub-completion',
  difficulty: 'medium',
  title: 'Logistics Service',
  language: 'python',
  created_at: '2026-09-14T00:00:00Z',
  files: [
    { path: 'inventory.py', content: SHORT_STARTER, role: 'starter' },
    {
      path: 'tests/test_inventory.py',
      content: 'def test_reserve(): ...\n',
      role: 'test',
    },
    { path: 'README.md', content: LONG_SPEC, role: 'spec' },
  ],
}

const submission = {
  id: '00000000-0000-0000-0000-000000000001',
  problem_id: PROBLEM_ID,
  status: 'completed',
  status_description: '',
  passed: false,
  cases: Array.from({ length: 14 }, (_, i) => ({
    test_id: `tests/test_inventory.py::test_case_${i + 1}`,
    path: 'tests/test_inventory.py',
    name: `test_reserve_case_${i + 1}`,
    passed: i < 11,
    message: i < 11 ? undefined : 'AssertionError: expected reservation',
  })),
  created_at: '2026-09-14T00:00:00Z',
}

/**
 * The problem is stubbed rather than read from the corpus so the spec/starter
 * size ratio is fixed. A seeded problem could be any shape, and the bug only
 * reproduces when the markdown is much taller than the code.
 */
function visitWorkspace() {
  cy.intercept('GET', `**/api/problems/${PROBLEM_ID}`, problem).as('getProblem')
  cy.intercept('POST', '**/api/submissions', submission).as('submit')
  // Run Tests grades ephemerally against /runs; the body is a subset of a
  // submission, so the same stub renders identically in the drawer.
  cy.intercept('POST', '**/api/runs', submission).as('run')

  cy.visit('/')
  signInTestUser()
  cy.visit(`/problems/${PROBLEM_ID}`)
  cy.wait('@getProblem')

  // Monaco fetches its bundle from a CDN, so give it room to appear.
  cy.get('[data-testid="editor-pane"] .monaco-editor', {
    timeout: 30_000,
  }).should('exist')
}

function expectNoDocumentScroll() {
  cy.document().then((doc) => {
    const el = doc.documentElement
    expect(
      el.scrollHeight,
      'document must not scroll — the workspace is viewport-locked',
    ).to.be.at.most(el.clientHeight)
  })
}

describe('problem workspace layout', () => {
  beforeEach(visitWorkspace)

  it('never scrolls the page, even when the spec dwarfs the starter file', () => {
    expectNoDocumentScroll()
  })

  it('sizes the editor to the column rather than to the page', () => {
    cy.get('[data-testid="editor-pane"]').then(($pane) => {
      const pane = $pane[0].getBoundingClientRect()

      expect(pane.height, 'editor must be visible').to.be.greaterThan(150)
      expect(pane.height, 'editor must not exceed the viewport').to.be.at.most(
        Cypress.config('viewportHeight'),
      )
    })
  })

  it('keeps the code visible when switching to the Files tab', () => {
    // The reported bug: the editor's height was derived from the sidebar's
    // content, so showing the short file list collapsed the editor to zero.
    cy.get('[data-testid="editor-pane"]')
      .invoke('outerHeight')
      .should('be.greaterThan', 150)

    cy.contains('button', 'Files').click()
    cy.contains('button', 'tests/test_inventory.py').should('be.visible')

    cy.get('[data-testid="editor-pane"]')
      .invoke('outerHeight')
      .should('be.greaterThan', 150)
    cy.get('[data-testid="editor-pane"] .monaco-editor').should('be.visible')
    expectNoDocumentScroll()
  })

  it('scrolls the README pane without moving the page', () => {
    cy.get('[data-testid="readme-pane"]').then(($pane) => {
      const pane = $pane[0]
      expect(
        pane.scrollHeight,
        'the long spec should overflow its pane (no statement in this fixture, so the README is the opening tab)',
      ).to.be.greaterThan(pane.clientHeight)

      pane.scrollTop = 400
    })

    cy.get('[data-testid="readme-pane"]')
      .invoke('prop', 'scrollTop')
      .should('be.greaterThan', 0)
    cy.document().its('documentElement.scrollTop').should('eq', 0)
  })

  it('shows the results bar at the bottom of the viewport without scrolling', () => {
    cy.get('[data-testid="results-drawer"]').then(($drawer) => {
      const rect = $drawer[0].getBoundingClientRect()
      const gap = Cypress.config('viewportHeight') - rect.bottom

      expect(
        gap,
        'results drawer must sit flush on the viewport bottom',
      ).to.be.closeTo(0, 2)
    })

    cy.contains('button', 'Test Results')
      .should('be.visible')
      .and('have.attr', 'aria-expanded', 'false')
  })

  it('opens the drawer on run and reports the score in the header bar', () => {
    cy.contains('button', 'Run Tests').click()
    cy.wait('@run')

    cy.contains('button', 'Test Results').should(
      'have.attr',
      'aria-expanded',
      'true',
    )
    cy.contains('11 / 14 tests passed').should('be.visible')
    cy.contains('test_reserve_case_1').should('be.visible')
    expectNoDocumentScroll()
  })

  it('caps the open drawer so it cannot crowd out the editor', () => {
    cy.contains('button', 'Run Tests').click()
    cy.wait('@run')

    cy.get('[data-testid="results-drawer"]').then(($drawer) => {
      const height = $drawer[0].getBoundingClientRect().height
      const viewport = Cypress.config('viewportHeight')

      // max-h-[min(280px,45%)] on the drawer root, plus its 36px header bar.
      expect(height, 'drawer must respect its cap').to.be.at.most(
        Math.min(280, viewport * 0.45) + 1,
      )
    })

    // A 14-case list is taller than the cap, so the list scrolls internally
    // rather than the drawer growing or the page scrolling. The scroller is
    // the ScrollArea viewport — the Root around it only positions.
    cy.get('[data-testid="results-list"]').then(($viewport) => {
      const viewport = $viewport[0]
      expect(viewport.scrollHeight).to.be.greaterThan(viewport.clientHeight)
    })
    expectNoDocumentScroll()
  })

  it('collapses the drawer again on a second click', () => {
    cy.contains('button', 'Run Tests').click()
    cy.wait('@run')
    cy.contains('test_reserve_case_1').should('be.visible')

    cy.contains('button', 'Test Results').click()

    cy.contains('button', 'Test Results').should(
      'have.attr',
      'aria-expanded',
      'false',
    )
    cy.contains('test_reserve_case_1').should('not.exist')
    // The score stays readable with the body closed.
    cy.contains('11 / 14 tests passed').should('be.visible')
  })

  it('keeps the candidate edits after a full page reload', () => {
    const marker = 'reservedmarker123'

    // `.monaco-editor` renders before @monaco-editor/react has subscribed to
    // model changes, so an edit made in that window shows in the editor but
    // never reaches React state (and so is never drafted). Let it settle.
    cy.wait(1000)

    // Type through Monaco's own command bus rather than the hidden textarea:
    // forced key events on that off-screen input are not reliably picked up,
    // while `type` goes through the same model edit path as real typing.
    cy.window().then((win) => {
      const monaco = (win as unknown as { monaco: MonacoGlobal }).monaco
      const editor = monaco.editor.getEditors()[0]
      editor.focus()
      editor.trigger('cypress', 'type', { text: marker })
    })
    cy.get('[data-testid="editor-pane"]').contains(marker).should('be.visible')

    // Let the debounced write land; the beforeunload flush is the backstop.
    cy.wait(700)
    cy.reload()

    cy.wait('@getProblem')
    cy.get('[data-testid="editor-pane"] .monaco-editor', {
      timeout: 30_000,
    }).should('be.visible')
    cy.get('[data-testid="editor-pane"]').contains(marker).should('be.visible')
  })

  it('relayouts the editor when the sidebar is collapsed', () => {
    // .overflow-guard is Monaco's own viewport element, so its width reflects
    // what Monaco believes its size to be — not merely the container's size.
    const GUARD = '[data-testid="editor-pane"] .monaco-editor .overflow-guard'

    cy.get(GUARD)
      .invoke('outerWidth')
      .then((before) => {
        cy.get('button[title="Collapse sidebar"]').click()

        cy.get(GUARD)
          .invoke('outerWidth')
          .should('be.greaterThan', Number(before))
      })
  })
})
