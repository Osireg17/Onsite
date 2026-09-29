import { describe, expect, it } from 'vitest'
import { parseUUID } from './uuid'

describe('parseUUID', () => {
  it('accepts canonical UUIDs without changing their value', () => {
    const value = '550e8400-e29b-41d4-a716-446655440000'
    expect(parseUUID(value)).toBe(value)
    expect(parseUUID(value.toUpperCase())).toBe(value.toUpperCase())
  })

  it.each([
    'not-a-uuid',
    '550e8400e29b41d4a716446655440000',
    '{550e8400-e29b-41d4-a716-446655440000}',
    ' 550e8400-e29b-41d4-a716-446655440000',
    '550e8400-e29b-41d4-a716-446655440000/other',
  ])('rejects a noncanonical id: %s', (value) => {
    expect(parseUUID(value)).toBeNull()
  })
})
