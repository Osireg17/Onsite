import { describe, expect, it, vi } from 'vitest'
import {
  completeTestSignInSecondFactor,
  type TestSignInAttempt,
} from './clerk-test-auth'

function makeSignIn(
  overrides: Partial<TestSignInAttempt> = {},
): TestSignInAttempt {
  return {
    status: 'complete',
    createdSessionId: 'session_123',
    supportedSecondFactors: [],
    prepareSecondFactor: vi.fn().mockResolvedValue(undefined),
    attemptSecondFactor: vi.fn(),
    ...overrides,
  }
}

describe('completeTestSignInSecondFactor', () => {
  it('completes the email-code challenge required for Device Trust', async () => {
    const complete = makeSignIn()
    const pending = makeSignIn({
      status: 'needs_client_trust',
      createdSessionId: null,
      supportedSecondFactors: [
        { strategy: 'email_code', emailAddressId: 'email_123' },
      ],
      attemptSecondFactor: vi.fn().mockResolvedValue(complete),
    })

    await expect(
      completeTestSignInSecondFactor(pending, '424242'),
    ).resolves.toBe(complete)
    expect(pending.prepareSecondFactor).toHaveBeenCalledWith({
      strategy: 'email_code',
      emailAddressId: 'email_123',
    })
    expect(pending.attemptSecondFactor).toHaveBeenCalledWith({
      strategy: 'email_code',
      code: '424242',
    })
  })

  it('rejects an incomplete factor before calling Clerk', async () => {
    const pending = makeSignIn({
      status: 'needs_client_trust',
      createdSessionId: null,
      supportedSecondFactors: [{ strategy: 'email_code' }],
    })

    await expect(
      completeTestSignInSecondFactor(pending, '424242'),
    ).rejects.toThrow(
      'Clerk offered email_code verification without an emailAddressId.',
    )
    expect(pending.prepareSecondFactor).not.toHaveBeenCalled()
    expect(pending.attemptSecondFactor).not.toHaveBeenCalled()
  })
})
