describe('App', () => {
  it('loads the Onsite smoke screen', () => {
    cy.visit('/')
    cy.contains('Practice reading codebases like an engineer.')
    cy.contains('Browse problems')
  })
})
