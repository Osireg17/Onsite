describe('App', () => {
  it('loads and shows the get started heading', () => {
    cy.visit('/')
    cy.contains('Get started')
  })
})
