import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { EmailAddressResource, UserResource } from '@clerk/react/types'
import { renderWithRouter } from '@/test-utils'
import { ProfilePage } from './ProfilePage'

const { mockNavigate, mockReverificationInvocation, mockUseUser } = vi.hoisted(
  () => ({
    mockNavigate: vi.fn(),
    mockReverificationInvocation: vi.fn(),
    mockUseUser: vi.fn(),
  }),
)

vi.mock('@clerk/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clerk/react')>()),
  useUser: mockUseUser,
  useReverification:
    <Args extends unknown[], Result>(
      operation: (...args: Args) => Promise<Result>,
    ) =>
    (...args: Args) => {
      mockReverificationInvocation()
      return operation(...args)
    },
}))

vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => mockNavigate,
}))

function makeEmail(
  id: string,
  emailAddress: string,
  status: 'unverified' | 'verified' = 'verified',
): EmailAddressResource {
  const email = {
    id,
    emailAddress,
    verification: { status },
    prepareVerification: vi.fn(),
    attemptVerification: vi.fn(),
    destroy: vi.fn().mockResolvedValue(undefined),
  } as unknown as EmailAddressResource

  vi.mocked(email.prepareVerification).mockResolvedValue(email)
  vi.mocked(email.attemptVerification).mockResolvedValue(email)
  return email
}

function makeUser(overrides: Partial<UserResource> = {}): UserResource {
  const primaryEmail = makeEmail('email_old', 'ada@example.com')
  const user = {
    id: 'user_123',
    firstName: 'Ada',
    lastName: 'Lovelace',
    fullName: 'Ada Lovelace',
    username: 'ada',
    imageUrl: 'https://example.com/ada.png',
    hasImage: true,
    primaryEmailAddress: primaryEmail,
    primaryEmailAddressId: primaryEmail.id,
    emailAddresses: [primaryEmail],
    createdAt: new Date('2024-01-02T12:00:00Z'),
    deleteSelfEnabled: true,
    update: vi.fn(),
    reload: vi.fn(),
    setProfileImage: vi.fn(),
    createEmailAddress: vi.fn(),
    delete: vi.fn(),
    ...overrides,
  } as unknown as UserResource

  vi.mocked(user.update).mockResolvedValue(user)
  vi.mocked(user.reload).mockResolvedValue(user)
  vi.mocked(user.setProfileImage).mockResolvedValue({} as never)
  vi.mocked(user.delete).mockResolvedValue(undefined)
  return user
}

async function renderProfile(user = makeUser()) {
  mockUseUser.mockReturnValue({
    isLoaded: true,
    isSignedIn: true,
    user,
  })
  await renderWithRouter(<ProfilePage />)
  return user
}

describe('ProfilePage', () => {
  beforeEach(() => {
    mockNavigate.mockReset()
    mockReverificationInvocation.mockReset()
  })

  afterEach(() => {
    mockUseUser.mockReset()
  })

  it('renders an explicit loading state before Clerk is ready', async () => {
    mockUseUser.mockReturnValue({
      isLoaded: false,
      isSignedIn: undefined,
      user: undefined,
    })

    await renderWithRouter(<ProfilePage />)

    expect(screen.getByRole('status')).toHaveTextContent('Loading your profile')
  })

  it('renders an unavailable state when Clerk has no signed-in user', async () => {
    mockUseUser.mockReturnValue({
      isLoaded: true,
      isSignedIn: false,
      user: null,
    })

    await renderWithRouter(<ProfilePage />)

    expect(screen.getByRole('status')).toHaveTextContent(
      'Your profile is unavailable',
    )
  })

  it('shows the user summary, membership date, and security route', async () => {
    await renderProfile()

    expect(
      screen.getByRole('heading', { name: 'Your profile' }),
    ).toBeInTheDocument()
    expect(screen.getAllByText('ada@example.com')[0]).toBeInTheDocument()
    expect(screen.getByText('Member since 2 January 2024')).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: /manage account security/i }),
    ).toHaveAttribute('href', '/profile/account')
  })

  it('trims and saves personal information without changing username case', async () => {
    const user = await renderProfile()

    fireEvent.change(screen.getByLabelText('First name'), {
      target: { value: ' Grace ' },
    })
    fireEvent.change(screen.getByLabelText('Username'), {
      target: { value: 'GraceHopper' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    await waitFor(() =>
      expect(user.update).toHaveBeenCalledWith({
        firstName: 'Grace',
        lastName: 'Lovelace',
        username: 'GraceHopper',
      }),
    )
    expect(mockReverificationInvocation).toHaveBeenCalledOnce()
    expect(await screen.findByText('Personal information saved.')).toBeVisible()
  })

  it('does not submit unchanged personal information', async () => {
    const user = await renderProfile()

    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
    expect(user.update).not.toHaveBeenCalled()
    expect(mockReverificationInvocation).not.toHaveBeenCalled()
  })

  it('preserves edited details and shows a mutation error', async () => {
    const user = makeUser()
    vi.mocked(user.update).mockRejectedValue(new Error('Username is taken.'))
    await renderProfile(user)

    fireEvent.change(screen.getByLabelText('Username'), {
      target: { value: 'already-used' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Username is taken.',
    )
    expect(screen.getByLabelText('Username')).toHaveValue('already-used')
  })

  it('uploads and removes the profile photo independently', async () => {
    const user = await renderProfile()
    const file = new File(['avatar'], 'avatar.png', { type: 'image/png' })

    fireEvent.change(screen.getByLabelText('Change photo'), {
      target: { files: [file] },
    })
    await waitFor(() =>
      expect(user.setProfileImage).toHaveBeenCalledWith({ file }),
    )

    fireEvent.click(screen.getByRole('button', { name: 'Remove photo' }))
    await waitFor(() =>
      expect(user.setProfileImage).toHaveBeenCalledWith({ file: null }),
    )
  })

  it('keeps avatar failures separate from the personal information form', async () => {
    const user = makeUser()
    vi.mocked(user.setProfileImage).mockRejectedValue(
      new Error('Image is too large.'),
    )
    await renderProfile(user)

    fireEvent.change(screen.getByLabelText('Change photo'), {
      target: {
        files: [new File(['avatar'], 'avatar.png', { type: 'image/png' })],
      },
    })

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Image is too large.',
    )
    expect(screen.getByLabelText('Username')).toHaveValue('ada')
    expect(user.update).not.toHaveBeenCalled()
  })

  it('rejects malformed and unchanged primary emails locally', async () => {
    const user = await renderProfile()

    fireEvent.click(screen.getByRole('button', { name: 'Edit email' }))
    const emailInput = screen.getByLabelText('New email address')
    const emailForm = emailInput.closest('form')!

    fireEvent.change(emailInput, { target: { value: 'not-an-email' } })
    fireEvent.submit(emailForm)
    expect(
      await screen.findByText('Enter a valid email address.'),
    ).toBeVisible()

    fireEvent.change(emailInput, { target: { value: ' ADA@example.com ' } })
    fireEvent.submit(emailForm)
    expect(
      await screen.findByText('That is already your primary email address.'),
    ).toBeVisible()
    expect(user.createEmailAddress).not.toHaveBeenCalled()
  })

  it('verifies, promotes, and replaces the primary email', async () => {
    const user = makeUser()
    const oldPrimary = user.primaryEmailAddress!
    const target = makeEmail('email_new', 'new@example.com', 'unverified')
    const verifiedTarget = makeEmail('email_new', 'new@example.com', 'verified')
    vi.mocked(target.attemptVerification).mockResolvedValue(verifiedTarget)
    vi.mocked(user.createEmailAddress).mockResolvedValue(target)
    await renderProfile(user)

    fireEvent.click(screen.getByRole('button', { name: 'Edit email' }))
    fireEvent.change(screen.getByLabelText('New email address'), {
      target: { value: 'new@example.com' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'Send verification code' }),
    )

    const codeInput = await screen.findByLabelText('Verification code')
    expect(user.createEmailAddress).toHaveBeenCalledWith({
      email: 'new@example.com',
    })
    expect(mockReverificationInvocation).toHaveBeenCalledOnce()
    expect(target.prepareVerification).toHaveBeenCalledWith({
      strategy: 'email_code',
    })

    fireEvent.change(codeInput, { target: { value: '123456' } })
    fireEvent.click(
      screen.getByRole('button', { name: 'Verify and replace email' }),
    )

    await waitFor(() =>
      expect(user.update).toHaveBeenCalledWith({
        primaryEmailAddressId: 'email_new',
      }),
    )
    expect(target.attemptVerification).toHaveBeenCalledWith({ code: '123456' })
    expect(oldPrimary.destroy).toHaveBeenCalledOnce()
    expect(await screen.findByText('Primary email updated.')).toBeVisible()
  })

  it('reuses a matching secondary email instead of creating a duplicate', async () => {
    const secondary = makeEmail(
      'email_secondary',
      'secondary@example.com',
      'unverified',
    )
    const user = makeUser()
    user.emailAddresses.push(secondary)
    await renderProfile(user)

    fireEvent.click(screen.getByRole('button', { name: 'Edit email' }))
    fireEvent.change(screen.getByLabelText('New email address'), {
      target: { value: 'SECONDARY@example.com' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'Send verification code' }),
    )

    await screen.findByLabelText('Verification code')
    expect(user.createEmailAddress).not.toHaveBeenCalled()
    expect(secondary.prepareVerification).toHaveBeenCalledWith({
      strategy: 'email_code',
    })
    expect(mockReverificationInvocation).not.toHaveBeenCalled()
  })

  it('cleans up a newly-created unverified email when cancelled', async () => {
    const user = makeUser()
    const target = makeEmail('email_new', 'new@example.com', 'unverified')
    vi.mocked(user.createEmailAddress).mockResolvedValue(target)
    await renderProfile(user)

    fireEvent.click(screen.getByRole('button', { name: 'Edit email' }))
    fireEvent.change(screen.getByLabelText('New email address'), {
      target: { value: 'new@example.com' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'Send verification code' }),
    )

    await screen.findByLabelText('Verification code')
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    await waitFor(() => expect(target.destroy).toHaveBeenCalledOnce())
    expect(screen.getByRole('button', { name: 'Edit email' })).toBeVisible()
  })

  it('supports resending codes and rejects malformed verification codes', async () => {
    const user = makeUser()
    const target = makeEmail('email_new', 'new@example.com', 'unverified')
    vi.mocked(user.createEmailAddress).mockResolvedValue(target)
    await renderProfile(user)

    fireEvent.click(screen.getByRole('button', { name: 'Edit email' }))
    fireEvent.change(screen.getByLabelText('New email address'), {
      target: { value: 'new@example.com' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'Send verification code' }),
    )
    await screen.findByLabelText('Verification code')

    fireEvent.click(screen.getByRole('button', { name: 'Resend code' }))
    await waitFor(() =>
      expect(target.prepareVerification).toHaveBeenCalledTimes(2),
    )

    fireEvent.change(screen.getByLabelText('Verification code'), {
      target: { value: '123' },
    })
    fireEvent.submit(
      screen.getByLabelText('Verification code').closest('form')!,
    )

    expect(
      await screen.findByText('Enter the six-digit verification code.'),
    ).toBeVisible()
    expect(target.attemptVerification).not.toHaveBeenCalled()
  })

  it('keeps the verification step open when Clerk rejects the code', async () => {
    const user = makeUser()
    const target = makeEmail('email_new', 'new@example.com', 'unverified')
    vi.mocked(target.attemptVerification).mockRejectedValue(
      new Error('Verification code is incorrect.'),
    )
    vi.mocked(user.createEmailAddress).mockResolvedValue(target)
    await renderProfile(user)

    fireEvent.click(screen.getByRole('button', { name: 'Edit email' }))
    fireEvent.change(screen.getByLabelText('New email address'), {
      target: { value: 'new@example.com' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'Send verification code' }),
    )
    const codeInput = await screen.findByLabelText('Verification code')

    fireEvent.change(codeInput, { target: { value: '123456' } })
    fireEvent.click(
      screen.getByRole('button', { name: 'Verify and replace email' }),
    )

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Verification code is incorrect.',
    )
    expect(screen.getByLabelText('Verification code')).toHaveValue('123456')
    expect(user.update).not.toHaveBeenCalled()
  })

  it('keeps a promoted email and links to security if old-email cleanup fails', async () => {
    const user = makeUser()
    const oldPrimary = user.primaryEmailAddress!
    const verifiedTarget = makeEmail(
      'email_secondary',
      'verified@example.com',
      'verified',
    )
    vi.mocked(oldPrimary.destroy).mockRejectedValue(new Error('cleanup failed'))
    user.emailAddresses.push(verifiedTarget)
    await renderProfile(user)

    fireEvent.click(screen.getByRole('button', { name: 'Edit email' }))
    fireEvent.change(screen.getByLabelText('New email address'), {
      target: { value: 'verified@example.com' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'Send verification code' }),
    )

    expect(
      await screen.findByText(/new email is primary.*could not be removed/i),
    ).toBeVisible()
    expect(
      screen.getByRole('link', { name: 'Open account security' }),
    ).toHaveAttribute('href', '/profile/account')
  })

  it('requires the exact primary email before deleting the account', async () => {
    const user = await renderProfile()

    fireEvent.click(screen.getByRole('button', { name: 'Delete account' }))
    const finalDelete = screen.getByRole('button', {
      name: 'Permanently delete account',
    })
    expect(finalDelete).toBeDisabled()

    fireEvent.change(screen.getByLabelText('Type ada@example.com to confirm'), {
      target: { value: 'ada@example.com' },
    })
    fireEvent.click(finalDelete)

    await waitFor(() => expect(user.delete).toHaveBeenCalledOnce())
    expect(mockReverificationInvocation).toHaveBeenCalledOnce()
    expect(mockNavigate).toHaveBeenCalledWith({ to: '/', replace: true })
  })

  it('uses DELETE as confirmation for an account without an email', async () => {
    const user = await renderProfile(
      makeUser({
        primaryEmailAddress: null,
        primaryEmailAddressId: null,
        emailAddresses: [],
      }),
    )

    fireEvent.click(screen.getByRole('button', { name: 'Delete account' }))
    fireEvent.change(screen.getByLabelText('Type DELETE to confirm'), {
      target: { value: 'DELETE' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'Permanently delete account' }),
    )

    await waitFor(() => expect(user.delete).toHaveBeenCalledOnce())
  })

  it('shows deletion failures and keeps the confirmation available', async () => {
    const user = makeUser()
    vi.mocked(user.delete).mockRejectedValue(
      new Error('Deletion could not be completed.'),
    )
    await renderProfile(user)

    fireEvent.click(screen.getByRole('button', { name: 'Delete account' }))
    fireEvent.change(screen.getByLabelText('Type ada@example.com to confirm'), {
      target: { value: 'ada@example.com' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'Permanently delete account' }),
    )

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Deletion could not be completed.',
    )
    expect(
      screen.getByRole('button', { name: 'Permanently delete account' }),
    ).toBeEnabled()
    expect(mockNavigate).not.toHaveBeenCalled()
  })

  it('does not expose a delete action when Clerk disables self-deletion', async () => {
    await renderProfile(makeUser({ deleteSelfEnabled: false }))

    expect(
      screen.getByText('Account deletion is unavailable for this account.'),
    ).toBeVisible()
    expect(
      screen.queryByRole('button', { name: 'Delete account' }),
    ).not.toBeInTheDocument()
  })
})
