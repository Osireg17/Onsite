import type { ReactNode } from 'react'
import { Check } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'

function Kw({ children }: { children: string }) {
  return <span className="text-primary">{children}</span>
}

function Fn({ children }: { children: string }) {
  return <span className="text-difficulty-medium">{children}</span>
}

function Str({ children }: { children: string }) {
  return <span className="text-pass">{children}</span>
}

function Num({ children }: { children: string }) {
  return <span className="text-difficulty-hard">{children}</span>
}

export function CodePreviewCard() {
  const lines: ReactNode[] = [
    <>
      <Kw>def</Kw> <Fn>apply_discount</Fn>(price, percent_off):
    </>,
    <>
      {'    '}
      <Str>
        {'"""Return the price after applying a percentage discount."""'}
      </Str>
    </>,
    <>
      {'    '}
      <Kw>if</Kw> percent_off {'<'} <Num>0</Num> <Kw>or</Kw> percent_off {'>'}{' '}
      <Num>100</Num>:
    </>,
    <>
      {'        '}
      <Kw>raise</Kw> ValueError(
      <Str>"percent_off must be between 0 and 100"</Str>)
    </>,
    <>
      {'    '}
      <Kw>return</Kw> <Kw>round</Kw>(price * (<Num>1</Num> - percent_off /{' '}
      <Num>100</Num>), <Num>2</Num>)
    </>,
  ]

  return (
    <Card className="w-full max-w-2xl overflow-hidden text-left">
      <div className="flex items-center justify-between border-b border-border px-4 py-3">
        <div className="flex items-center gap-3">
          <div className="flex gap-1.5">
            <div className="size-3 rounded-full bg-[#ff5f57]" />
            <div className="size-3 rounded-full bg-[#febc2e]" />
            <div className="size-3 rounded-full bg-[#28c840]" />
          </div>
          <span className="text-sm text-muted-foreground">pricing.py</span>
        </div>
        <Badge className="gap-1 border-pass/20 bg-pass/10 text-pass">
          <Check className="size-3" />3 of 3 tests passed
        </Badge>
      </div>
      <div className="px-4 py-4">
        <pre className="font-mono text-sm">
          {lines.map((line, i) => (
            <div key={i} className="flex gap-4 leading-6">
              <span className="w-4 select-none text-right text-muted-foreground/50">
                {i + 1}
              </span>
              <span>{line}</span>
            </div>
          ))}
        </pre>
      </div>
    </Card>
  )
}
