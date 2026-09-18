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

  await signIn.prepareSecondFactor(
    factor.strategy === 'email_code'
      ? { strategy: 'email_code', emailAddressId: factor.emailAddressId! }
      : { strategy: 'phone_code', phoneNumberId: factor.phoneNumberId! },
  )

  return signIn.attemptSecondFactor({
    strategy: factor.strategy as 'email_code' | 'phone_code',
    code: verificationCode,
  })
}
