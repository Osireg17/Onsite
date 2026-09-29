import type { UUID } from './types'

const CANONICAL_UUID =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export function parseUUID(value: string): UUID | null {
  return CANONICAL_UUID.test(value) ? (value as UUID) : null
}
