import { useEffect, useMemo, useState } from 'react'
import { Bug } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Spinner } from '@/components/ui/spinner'
import { toast } from '@/components/ui/toast'
import {
  IMAGE_TYPES,
  MAX_MESSAGE_LENGTH,
  MAX_TITLE_LENGTH,
  validateBugReport,
} from '@/lib/bugReport'
import { useReportBug } from '@/lib/queries/bugReports'

const inputClass =
  'w-full rounded-lg border border-input bg-background px-2.5 py-1.5 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 aria-invalid:border-destructive'

export function ReportBugDialog() {
  const [open, setOpen] = useState(false)
  const [title, setTitle] = useState('')
  const [message, setMessage] = useState('')
  const [image, setImage] = useState<File | null>(null)
  const [submitted, setSubmitted] = useState(false)
  const { mutate, isPending, reset } = useReportBug()

  const errors = validateBugReport(title, message, image)
  const shown = submitted ? errors : {}

  const previewUrl = useMemo(
    () => (image && !errors.image ? URL.createObjectURL(image) : null),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- errors.image derives from image
    [image],
  )
  useEffect(
    () => () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl)
    },
    [previewUrl],
  )

  function handleOpenChange(next: boolean) {
    setOpen(next)
    if (!next) {
      setTitle('')
      setMessage('')
      setImage(null)
      setSubmitted(false)
      reset()
    }
  }

  function handleSubmit(event: React.FormEvent) {
    event.preventDefault()
    setSubmitted(true)
    if (Object.keys(errors).length > 0) return

    mutate(
      {
        title: title.trim(),
        message: message.trim(),
        image: image ?? undefined,
      },
      {
        onSuccess: () => {
          handleOpenChange(false)
          toast.add({ type: 'success', title: 'Thanks, bug report sent' })
        },
        onError: (error) =>
          toast.add({
            type: 'error',
            title: 'Could not send the report',
            description: error.message,
          }),
      },
    )
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger
        render={
          <Button type="button" variant="ghost" size="sm">
            <Bug />
            <span className="hidden sm:inline">Report a bug</span>
          </Button>
        }
        aria-label="Report a bug"
      />
      <DialogContent>
        <form onSubmit={handleSubmit} noValidate className="contents">
          <DialogHeader>
            <DialogTitle>Report a bug</DialogTitle>
            <DialogDescription>
              Tell us what went wrong. A screenshot helps.
            </DialogDescription>
          </DialogHeader>

          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="bug-title">Title</FieldLabel>
              <input
                id="bug-title"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                maxLength={MAX_TITLE_LENGTH}
                aria-invalid={!!shown.title}
                className={inputClass}
              />
              <FieldError>{shown.title}</FieldError>
            </Field>

            <Field>
              <FieldLabel htmlFor="bug-message">Description</FieldLabel>
              <textarea
                id="bug-message"
                value={message}
                onChange={(e) => setMessage(e.target.value)}
                maxLength={MAX_MESSAGE_LENGTH}
                rows={5}
                aria-invalid={!!shown.message}
                className={inputClass}
              />
              <FieldError>{shown.message}</FieldError>
            </Field>

            <Field>
              <FieldLabel htmlFor="bug-image">Screenshot (optional)</FieldLabel>
              <input
                id="bug-image"
                type="file"
                accept={IMAGE_TYPES.join(',')}
                onChange={(e) => setImage(e.target.files?.[0] ?? null)}
                aria-invalid={!!shown.image}
                className="text-sm file:mr-3 file:rounded-md file:border-0 file:bg-muted file:px-3 file:py-1.5 file:text-sm"
              />
              <FieldError>{shown.image}</FieldError>
              {previewUrl ? (
                <img
                  src={previewUrl}
                  alt="Screenshot preview"
                  className="max-h-40 w-fit rounded-md border"
                />
              ) : null}
            </Field>
          </FieldGroup>

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => handleOpenChange(false)}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={isPending}>
              {isPending ? <Spinner aria-hidden="true" /> : null}
              Send report
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
