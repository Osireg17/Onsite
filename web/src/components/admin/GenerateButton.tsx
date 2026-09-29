import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { toast } from '@/components/ui/toast'
import { useStartGeneration } from '@/lib/queries/admin'

type GenerateButtonProps = {
  /** A queued or running run is visible; the generator would 409 anyway. */
  runActive: boolean
}

export function GenerateButton({ runActive }: GenerateButtonProps) {
  const { mutate, isPending } = useStartGeneration()
  const busy = isPending || runActive

  function handleClick() {
    mutate(undefined, {
      onSuccess: ({ outcome }) =>
        toast.add(
          outcome === 'started'
            ? { type: 'success', title: 'Generation run queued' }
            : { type: 'info', title: 'A generation run is already active' },
        ),
      onError: (error) =>
        toast.add({
          type: 'error',
          title: 'Could not start generation',
          description: error.message,
        }),
    })
  }

  return (
    <Button type="button" onClick={handleClick} disabled={busy}>
      {busy ? <Spinner aria-hidden="true" /> : null}
      {runActive ? 'Run in progress' : 'Generate problems'}
    </Button>
  )
}
