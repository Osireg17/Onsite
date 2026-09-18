import { useRef, useState, type FormEvent } from 'react'
import { useReverification, useUser } from '@clerk/react'
import type { EmailAddressResource, UserResource } from '@clerk/react/types'
import { Link, useNavigate } from '@tanstack/react-router'
import {
  ArrowRight,
  AtSign,
  CalendarDays,
  Camera,
  Mail,
  ShieldCheck,
  Trash2,
} from 'lucide-react'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Spinner } from '@/components/ui/spinner'
import { formatMemberSince, getClerkErrorMessage } from '@/lib/profile'
import { cn } from '@/lib/utils'

// === CONTEXT ===
// Purpose: Render and manage the signed-in user's custom Onsite profile.
// Reference: src/components/problems/ProblemBrowse.tsx:93
//
// === DEPENDENCIES ===
// Clerk owns identity storage, verification, reverification, and deletion.
// TanStack Router owns navigation to advanced security and post-delete home.
// Existing UI primitives preserve Onsite's visual and accessibility patterns.

const inputClassName =
  'h-9 w-full rounded-lg border border-input bg-background px-3 text-sm outline-none transition-shadow placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50'

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const EMAIL_CODE_PATTERN = /^\d{6}$/

type FeedbackTone = 'error' | 'success' | 'warning'

interface Feedback {
  message: string
  tone: FeedbackTone
}

export function ProfilePage() {
  const { isLoaded, isSignedIn, user } = useUser()

  if (!isLoaded) {
    return <PageStatus>Loading your profile…</PageStatus>
  }

  if (!isSignedIn || !user) {
    return <PageStatus>Your profile is unavailable.</PageStatus>
  }

  return <ProfileSettings user={user} />
}

function ProfileSettings({ user }: { user: UserResource }) {
  const navigate = useNavigate()
  const avatarInputRef = useRef<HTMLInputElement>(null)

  const [firstName, setFirstName] = useState(user.firstName ?? '')
  const [lastName, setLastName] = useState(user.lastName ?? '')
  const [username, setUsername] = useState(user.username ?? '')
  const [detailsPending, setDetailsPending] = useState(false)
  const [detailsFeedback, setDetailsFeedback] = useState<Feedback | null>(null)

  const [avatarPending, setAvatarPending] = useState(false)
  const [avatarFeedback, setAvatarFeedback] = useState<Feedback | null>(null)

  const [emailStep, setEmailStep] = useState<'idle' | 'editing' | 'verifying'>(
    'idle',
  )
  const [emailInput, setEmailInput] = useState('')
  const [emailCode, setEmailCode] = useState('')
  const [emailTarget, setEmailTarget] = useState<EmailAddressResource | null>(
    null,
  )
  const [emailTargetCreated, setEmailTargetCreated] = useState(false)
  const [previousPrimaryEmail, setPreviousPrimaryEmail] =
    useState<EmailAddressResource | null>(null)
  const [emailPending, setEmailPending] = useState(false)
  const [emailFeedback, setEmailFeedback] = useState<Feedback | null>(null)

  const [deleteExpanded, setDeleteExpanded] = useState(false)
  const [deleteConfirmation, setDeleteConfirmation] = useState('')
  const [deletePending, setDeletePending] = useState(false)
  const [deleteFeedback, setDeleteFeedback] = useState<Feedback | null>(null)

  const updatePersonalInformation = useReverification(
    (details: {
      firstName: string | null
      lastName: string | null
      username: string | null
    }) => user.update(details),
  )
  const createEmailAddress = useReverification((email: string) =>
    user.createEmailAddress({ email }),
  )
  const deleteUser = useReverification(() => user.delete())

  const primaryEmail = user.primaryEmailAddress
  const primaryEmailValue = primaryEmail?.emailAddress ?? ''
  const displayName =
    user.fullName || user.username || primaryEmailValue || 'Onsite member'
  const memberSince = user.createdAt
    ? formatMemberSince(user.createdAt)
    : 'Date unavailable'
  const normalizedDetails = {
    firstName: firstName.trim(),
    lastName: lastName.trim(),
    username: username.trim(),
  }
  const detailsChanged =
    normalizedDetails.firstName !== (user.firstName ?? '') ||
    normalizedDetails.lastName !== (user.lastName ?? '') ||
    normalizedDetails.username !== (user.username ?? '')
  const deleteToken = primaryEmailValue || 'DELETE'
  const deleteConfirmed = deleteConfirmation === deleteToken

  async function handleAvatarChange(file: File | null) {
    if (!file) return

    setAvatarPending(true)
    setAvatarFeedback(null)
    try {
      await user.setProfileImage({ file })
      await user.reload()
      setAvatarFeedback({ message: 'Profile photo updated.', tone: 'success' })
    } catch (error) {
      setAvatarFeedback({ message: getClerkErrorMessage(error), tone: 'error' })
    } finally {
      setAvatarPending(false)
      if (avatarInputRef.current) avatarInputRef.current.value = ''
    }
  }

  async function handleAvatarRemove() {
    setAvatarPending(true)
    setAvatarFeedback(null)
    try {
      await user.setProfileImage({ file: null })
      await user.reload()
      setAvatarFeedback({ message: 'Profile photo removed.', tone: 'success' })
    } catch (error) {
      setAvatarFeedback({ message: getClerkErrorMessage(error), tone: 'error' })
    } finally {
      setAvatarPending(false)
    }
  }

  async function handleDetailsSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!detailsChanged || detailsPending) return

    setDetailsPending(true)
    setDetailsFeedback(null)
    try {
      await updatePersonalInformation({
        firstName: normalizedDetails.firstName || null,
        lastName: normalizedDetails.lastName || null,
        username: normalizedDetails.username || null,
      })
      const refreshedUser = await user.reload()
      setFirstName(refreshedUser.firstName ?? '')
      setLastName(refreshedUser.lastName ?? '')
      setUsername(refreshedUser.username ?? '')
      setDetailsFeedback({
        message: 'Personal information saved.',
        tone: 'success',
      })
    } catch (error) {
      setDetailsFeedback({
        message: getClerkErrorMessage(error),
        tone: 'error',
      })
    } finally {
      setDetailsPending(false)
    }
  }

  function resetEmailFlow(feedback: Feedback | null = null) {
    setEmailStep('idle')
    setEmailInput('')
    setEmailCode('')
    setEmailTarget(null)
    setEmailTargetCreated(false)
    setPreviousPrimaryEmail(null)
    setEmailFeedback(feedback)
  }

  async function promoteEmail(
    target: EmailAddressResource,
    oldPrimary: EmailAddressResource | null,
  ) {
    await user.update({ primaryEmailAddressId: target.id })

    let removalFailed = false
    if (oldPrimary && oldPrimary.id !== target.id) {
      try {
        await oldPrimary.destroy()
      } catch {
        removalFailed = true
      }
    }

    await user.reload()
    resetEmailFlow(
      removalFailed
        ? {
            message:
              'Your new email is primary, but the previous address could not be removed. Finish cleanup in account security.',
            tone: 'warning',
          }
        : { message: 'Primary email updated.', tone: 'success' },
    )
  }

  async function handleEmailSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const nextEmail = emailInput.trim()

    if (!EMAIL_PATTERN.test(nextEmail)) {
      setEmailFeedback({
        message: 'Enter a valid email address.',
        tone: 'error',
      })
      return
    }
    if (nextEmail.toLowerCase() === primaryEmailValue.toLowerCase()) {
      setEmailFeedback({
        message: 'That is already your primary email address.',
        tone: 'error',
      })
      return
    }

    setEmailPending(true)
    setEmailFeedback(null)
    try {
      const existingAddress = user.emailAddresses.find(
        (address) =>
          address.emailAddress.toLowerCase() === nextEmail.toLowerCase(),
      )
      const target = existingAddress ?? (await createEmailAddress(nextEmail))

      setEmailTarget(target)
      setEmailTargetCreated(!existingAddress)
      setPreviousPrimaryEmail(primaryEmail)

      if (target.verification.status === 'verified') {
        await promoteEmail(target, primaryEmail)
      } else {
        const preparedTarget = await target.prepareVerification({
          strategy: 'email_code',
        })
        setEmailTarget(preparedTarget)
        setEmailStep('verifying')
        setEmailFeedback({
          message: `We sent a verification code to ${target.emailAddress}.`,
          tone: 'success',
        })
      }
    } catch (error) {
      setEmailFeedback({ message: getClerkErrorMessage(error), tone: 'error' })
    } finally {
      setEmailPending(false)
    }
  }

  async function handleEmailVerify(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!emailTarget || !EMAIL_CODE_PATTERN.test(emailCode)) {
      setEmailFeedback({
        message: 'Enter the six-digit verification code.',
        tone: 'error',
      })
      return
    }

    setEmailPending(true)
    setEmailFeedback(null)
    try {
      const verifiedTarget = await emailTarget.attemptVerification({
        code: emailCode,
      })
      if (verifiedTarget.verification.status !== 'verified') {
        setEmailTarget(verifiedTarget)
        setEmailFeedback({
          message: 'That code could not be verified. Try again.',
          tone: 'error',
        })
        return
      }
      await promoteEmail(verifiedTarget, previousPrimaryEmail)
    } catch (error) {
      setEmailFeedback({ message: getClerkErrorMessage(error), tone: 'error' })
    } finally {
      setEmailPending(false)
    }
  }

  async function handleEmailResend() {
    if (!emailTarget || emailPending) return

    setEmailPending(true)
    setEmailFeedback(null)
    try {
      const preparedTarget = await emailTarget.prepareVerification({
        strategy: 'email_code',
      })
      setEmailTarget(preparedTarget)
      setEmailFeedback({
        message: `We sent another code to ${emailTarget.emailAddress}.`,
        tone: 'success',
      })
    } catch (error) {
      setEmailFeedback({ message: getClerkErrorMessage(error), tone: 'error' })
    } finally {
      setEmailPending(false)
    }
  }

  async function handleEmailCancel() {
    setEmailPending(true)
    if (
      emailTargetCreated &&
      emailTarget &&
      emailTarget.verification.status !== 'verified'
    ) {
      try {
        await emailTarget.destroy()
      } catch {
        // Cleanup is best-effort; cancellation must still reset the local UI.
      }
    }
    resetEmailFlow()
    setEmailPending(false)
  }

  async function handleDeleteAccount(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!deleteConfirmed || deletePending) return

    setDeletePending(true)
    setDeleteFeedback(null)
    try {
      await deleteUser()
      await navigate({ to: '/', replace: true })
    } catch (error) {
      setDeleteFeedback({
        message: getClerkErrorMessage(error),
        tone: 'error',
      })
      setDeletePending(false)
    }
  }

  return (
    <div className="mx-auto w-full max-w-4xl px-4 py-8 sm:px-6 sm:py-12">
      <header className="mb-8">
        <h1 className="text-3xl font-semibold tracking-tight">Your profile</h1>
        <p className="mt-2 max-w-2xl text-muted-foreground">
          Keep your personal details and sign-in email up to date.
        </p>
      </header>

      <Card className="mb-6">
        <CardContent className="flex flex-col gap-5 sm:flex-row sm:items-center">
          <img
            src={user.imageUrl}
            alt={`${displayName}'s avatar`}
            className="size-20 rounded-full border bg-muted object-cover"
          />
          <div className="min-w-0 flex-1">
            <h2 className="truncate text-xl font-semibold">{displayName}</h2>
            {user.username ? (
              <ProfileFact icon={<AtSign />} value={user.username} />
            ) : null}
            {primaryEmailValue ? (
              <ProfileFact icon={<Mail />} value={primaryEmailValue} />
            ) : null}
            <ProfileFact
              icon={<CalendarDays />}
              value={`Member since ${memberSince}`}
            />
          </div>
        </CardContent>
      </Card>

      <div className="space-y-6">
        <Card>
          <CardHeader>
            <CardTitle>Profile photo</CardTitle>
            <CardDescription>
              Choose the image other Onsite users will see.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="flex flex-wrap items-center gap-3">
              <input
                ref={avatarInputRef}
                id="profile-avatar"
                type="file"
                accept="image/*"
                className="sr-only"
                disabled={avatarPending}
                onChange={(event) =>
                  void handleAvatarChange(event.target.files?.[0] ?? null)
                }
              />
              <label
                htmlFor="profile-avatar"
                className={cn(
                  buttonVariants({ variant: 'outline' }),
                  avatarPending && 'pointer-events-none opacity-50',
                )}
              >
                {avatarPending ? <Spinner /> : <Camera />}
                {avatarPending ? 'Updating…' : 'Change photo'}
              </label>
              {user.hasImage ? (
                <Button
                  type="button"
                  variant="ghost"
                  disabled={avatarPending}
                  onClick={() => void handleAvatarRemove()}
                >
                  <Trash2 />
                  Remove photo
                </Button>
              ) : null}
            </div>
            <FeedbackMessage feedback={avatarFeedback} />
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Personal information</CardTitle>
            <CardDescription>
              Update the name and username associated with your account.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form className="space-y-5" onSubmit={handleDetailsSubmit}>
              <FieldGroup className="grid sm:grid-cols-2">
                <TextField
                  id="profile-first-name"
                  label="First name"
                  name="firstName"
                  autoComplete="given-name"
                  value={firstName}
                  disabled={detailsPending}
                  onChange={setFirstName}
                />
                <TextField
                  id="profile-last-name"
                  label="Last name"
                  name="lastName"
                  autoComplete="family-name"
                  value={lastName}
                  disabled={detailsPending}
                  onChange={setLastName}
                />
              </FieldGroup>
              <TextField
                id="profile-username"
                label="Username"
                name="username"
                autoComplete="username"
                value={username}
                disabled={detailsPending}
                onChange={setUsername}
              />
              <div className="flex flex-wrap items-center gap-3">
                <Button
                  type="submit"
                  disabled={!detailsChanged || detailsPending}
                >
                  {detailsPending ? <Spinner /> : null}
                  {detailsPending ? 'Saving…' : 'Save changes'}
                </Button>
                <FeedbackMessage feedback={detailsFeedback} inline />
              </div>
            </form>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Primary email</CardTitle>
            <CardDescription>
              Changing your email requires a verification code.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {emailStep === 'idle' ? (
              <div className="flex flex-wrap items-center justify-between gap-4">
                <div className="min-w-0">
                  <p className="truncate font-medium">
                    {primaryEmailValue || 'No primary email'}
                  </p>
                  <p className="mt-1 text-sm text-muted-foreground">
                    Used for account communication and sign-in.
                  </p>
                </div>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    setEmailInput(primaryEmailValue)
                    setEmailFeedback(null)
                    setEmailStep('editing')
                  }}
                >
                  Edit email
                </Button>
              </div>
            ) : null}

            {emailStep === 'editing' ? (
              <form className="space-y-4" onSubmit={handleEmailSubmit}>
                <TextField
                  id="profile-email"
                  label="New email address"
                  name="email"
                  type="email"
                  autoComplete="email"
                  required
                  value={emailInput}
                  disabled={emailPending}
                  onChange={setEmailInput}
                />
                <EmailActions
                  pending={emailPending}
                  primaryLabel="Send verification code"
                  pendingLabel="Sending…"
                  onCancel={() => resetEmailFlow()}
                />
              </form>
            ) : null}

            {emailStep === 'verifying' ? (
              <form className="space-y-4" onSubmit={handleEmailVerify}>
                <TextField
                  id="profile-email-code"
                  label="Verification code"
                  name="code"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  pattern="[0-9]{6}"
                  maxLength={6}
                  required
                  value={emailCode}
                  disabled={emailPending}
                  onChange={setEmailCode}
                  description={`Enter the code sent to ${emailTarget?.emailAddress ?? emailInput}.`}
                />
                <div className="flex flex-wrap gap-3">
                  <Button type="submit" disabled={emailPending}>
                    {emailPending ? <Spinner /> : null}
                    {emailPending ? 'Verifying…' : 'Verify and replace email'}
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    disabled={emailPending}
                    onClick={() => void handleEmailResend()}
                  >
                    Resend code
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    disabled={emailPending}
                    onClick={() => void handleEmailCancel()}
                  >
                    Cancel
                  </Button>
                </div>
              </form>
            ) : null}

            <FeedbackMessage feedback={emailFeedback} />
            {emailFeedback?.tone === 'warning' ? (
              <Link
                to="/profile/account/$"
                params={{ _splat: '' }}
                className="mt-2 inline-block text-sm font-medium text-primary underline-offset-4 hover:underline"
              >
                Open account security
              </Link>
            ) : null}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Account security</CardTitle>
            <CardDescription>
              Manage passwords, multi-factor authentication, connected accounts,
              and active sessions with Clerk.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Link
              to="/profile/account/$"
              params={{ _splat: '' }}
              className={buttonVariants({ variant: 'outline' })}
            >
              <ShieldCheck />
              Manage account security
              <ArrowRight />
            </Link>
          </CardContent>
        </Card>

        <Card className="ring-destructive/30">
          <CardHeader>
            <CardTitle className="text-destructive">Delete account</CardTitle>
            <CardDescription>
              Permanently remove your Onsite account and Clerk identity. This
              action cannot be undone.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {!user.deleteSelfEnabled ? (
              <p className="text-sm text-muted-foreground">
                Account deletion is unavailable for this account.
              </p>
            ) : deleteExpanded ? (
              <form className="space-y-4" onSubmit={handleDeleteAccount}>
                <TextField
                  id="profile-delete-confirmation"
                  label={`Type ${deleteToken} to confirm`}
                  name="deleteConfirmation"
                  autoComplete="off"
                  value={deleteConfirmation}
                  disabled={deletePending}
                  onChange={setDeleteConfirmation}
                />
                <div className="flex flex-wrap gap-3">
                  <Button
                    type="submit"
                    variant="destructive"
                    disabled={!deleteConfirmed || deletePending}
                  >
                    {deletePending ? <Spinner /> : <Trash2 />}
                    {deletePending ? 'Deleting…' : 'Permanently delete account'}
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    disabled={deletePending}
                    onClick={() => {
                      setDeleteExpanded(false)
                      setDeleteConfirmation('')
                      setDeleteFeedback(null)
                    }}
                  >
                    Cancel
                  </Button>
                </div>
                <FeedbackMessage feedback={deleteFeedback} />
              </form>
            ) : (
              <Button
                type="button"
                variant="destructive"
                onClick={() => setDeleteExpanded(true)}
              >
                <Trash2 />
                Delete account
              </Button>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  )
}

function ProfileFact({
  icon,
  value,
}: {
  icon: React.ReactElement
  value: string
}) {
  return (
    <p className="mt-1 flex items-center gap-1.5 text-sm text-muted-foreground">
      <span className="[&_svg]:size-3.5" aria-hidden="true">
        {icon}
      </span>
      <span className="truncate">{value}</span>
    </p>
  )
}

function PageStatus({ children }: { children: string }) {
  return (
    <div
      className="flex min-h-64 items-center justify-center gap-2 p-8 text-muted-foreground"
      role="status"
    >
      <Spinner aria-hidden="true" role="presentation" />
      <span className="text-sm">{children}</span>
    </div>
  )
}

interface TextFieldProps extends Omit<
  React.ComponentProps<'input'>,
  'onChange'
> {
  description?: string
  label: string
  onChange: (value: string) => void
}

function TextField({
  description,
  id,
  label,
  onChange,
  ...props
}: TextFieldProps) {
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <input
        id={id}
        className={inputClassName}
        onChange={(event) => onChange(event.target.value)}
        {...props}
      />
      {description ? <FieldDescription>{description}</FieldDescription> : null}
    </Field>
  )
}

function EmailActions({
  onCancel,
  pending,
  pendingLabel,
  primaryLabel,
}: {
  onCancel: () => void
  pending: boolean
  pendingLabel: string
  primaryLabel: string
}) {
  return (
    <div className="flex flex-wrap gap-3">
      <Button type="submit" disabled={pending}>
        {pending ? <Spinner /> : null}
        {pending ? pendingLabel : primaryLabel}
      </Button>
      <Button
        type="button"
        variant="ghost"
        disabled={pending}
        onClick={onCancel}
      >
        Cancel
      </Button>
    </div>
  )
}

function FeedbackMessage({
  feedback,
  inline = false,
}: {
  feedback: Feedback | null
  inline?: boolean
}) {
  if (!feedback) return null

  if (feedback.tone === 'error') {
    return (
      <FieldError className={cn(!inline && 'mt-3')}>
        {feedback.message}
      </FieldError>
    )
  }

  return (
    <p
      className={cn(
        'text-sm',
        !inline && 'mt-3',
        feedback.tone === 'success' && 'text-pass',
        feedback.tone === 'warning' && 'text-difficulty-medium',
      )}
      role="status"
      aria-live="polite"
    >
      {feedback.message}
    </p>
  )
}
