import { useEffect, useRef, useState } from 'react'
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

// The object URL is created and revoked in the same effect so every URL is
// released, even if React discards or replays a render.
function ImagePreview({ file }: { file: File }) {
  const ref = useRef<HTMLImageElement>(null)
  useEffect(() => {
    const url = URL.createObjectURL(file)
    if (ref.current) ref.current.src = url
    return () => URL.revokeObjectURL(url)
  }, [file])
  return (
    <img
      ref={ref}
      alt="Screenshot preview"
      className="max-h-40 w-fit rounded-md border"
    />
  )
}

function errorDescription(error: unknown) {
  return error instanceof Error && error.message
    ? error.message
    : 'Something went wrong. Please try again.'
}

export function ReportBugDialog() {
  const [open, setOpen] = useState(false)
  const [title, setTitle] = useState('')
  const [message, setMessage] = useState('')
  const [image, setImage] = useState<File | null>(null)
  const [submitted, setSubmitted] = useState(false)
  const { mutate, isPending, reset } = useReportBug()

  const errors = validateBugReport(title, message, image)
  const shown = submitted ? errors : {}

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
            description: errorDescription(error),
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
      <DialogContent className="sm:max-w-lg">
        <form onSubmit={handleSubmit} noValidate className="contents">
          <DialogHeader>
            <DialogTitle>Report a bug</DialogTitle>
            <DialogDescription>
              Tell us what went wrong. A screenshot helps.
            </DialogDescription>
          </DialogHeader>

          <div className="-mx-4 max-h-[50vh] overflow-y-auto px-4">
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
                <FieldLabel htmlFor="bug-image">
                  Screenshot (optional)
                </FieldLabel>
                <input
                  id="bug-image"
                  type="file"
                  accept={IMAGE_TYPES.join(',')}
                  onChange={(e) => setImage(e.target.files?.[0] ?? null)}
                  aria-invalid={!!shown.image}
                  className="text-sm file:mr-3 file:rounded-md file:border-0 file:bg-muted file:px-3 file:py-1.5 file:text-sm"
                />
                <FieldError>{shown.image}</FieldError>
                {image && !errors.image ? <ImagePreview file={image} /> : null}
              </Field>
            </FieldGroup>
          </div>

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
