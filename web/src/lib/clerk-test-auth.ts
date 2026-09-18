export interface TestSecondFactor {
  strategy: string
  emailAddressId?: string
  phoneNumberId?: string
}

type PrepareCodeFactor =
  | { strategy: 'email_code'; emailAddressId: string }
  | { strategy: 'phone_code'; phoneNumberId: string }

type AttemptCodeFactor = {
  strategy: 'email_code' | 'phone_code'
  code: string
}

export interface TestSignInAttempt {
  status: string | null
  createdSessionId: string | null
  supportedSecondFactors?: TestSecondFactor[] | null
  prepareSecondFactor(params: PrepareCodeFactor): Promise<unknown>
  attemptSecondFactor(params: AttemptCodeFactor): Promise<TestSignInAttempt>
}

export async function completeTestSignInSecondFactor(
  signIn: TestSignInAttempt,
  verificationCode: string,
): Promise<TestSignInAttempt> {
  if (
    signIn.status !== 'needs_second_factor' &&
    signIn.status !== 'needs_client_trust'
  ) {
    return signIn
  }

  const factors = signIn.supportedSecondFactors ?? []
  const factor = factors.find(
    (candidate) =>
      candidate.strategy === 'email_code' ||
      candidate.strategy === 'phone_code',
  )

  if (!factor) {
    throw new Error(
      'Clerk requires a second factor, but none of the supported ones ' +
        `(email_code, phone_code) are available: ${JSON.stringify(factors)}`,
    )
  }

  let prepareParams: PrepareCodeFactor
  if (factor.strategy === 'email_code') {
    if (!factor.emailAddressId) {
      throw new Error(
        'Clerk offered email_code verification without an emailAddressId.',
      )
    }
    prepareParams = {
      strategy: 'email_code',
      emailAddressId: factor.emailAddressId,
    }
  } else {
    if (!factor.phoneNumberId) {
      throw new Error(
        'Clerk offered phone_code verification without a phoneNumberId.',
      )
    }
    prepareParams = {
      strategy: 'phone_code',
      phoneNumberId: factor.phoneNumberId,
    }
  }

  await signIn.prepareSecondFactor(prepareParams)

  return signIn.attemptSecondFactor({
    strategy: factor.strategy as 'email_code' | 'phone_code',
    code: verificationCode,
  })
}
