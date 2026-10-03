import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { cn } from '@/lib/utils'
import { ScrollArea } from '@/components/ui/scroll-area'

interface MarkdownPaneProps {
  content: string
  testId: string
}

/** A scrollable sidebar pane that renders markdown (problem statement, README). */
export function MarkdownPane({ content, testId }: MarkdownPaneProps) {
  return (
    <ScrollArea className="h-full" viewportProps={{ 'data-testid': testId }}>
      <div
        className={cn(
          'prose prose-sm dark:prose-invert max-w-none px-4 py-4',
          // Scale headings for sidebar — article defaults are too large
          '[&_h1]:mt-0 [&_h1]:mb-3 [&_h1]:text-base [&_h1]:font-bold [&_h1]:leading-snug',
          '[&_h2]:mt-5 [&_h2]:mb-2 [&_h2]:text-sm [&_h2]:font-semibold',
          '[&_h3]:mt-4 [&_h3]:mb-1 [&_h3]:text-xs [&_h3]:font-semibold [&_h3]:text-foreground/80',
          // Long code in headings (function signatures) should word-wrap
          '[&_h3_code]:break-all [&_h3_code]:font-normal',
          // Tighter paragraph and list rhythm
          '[&_p]:my-2 [&_p]:leading-relaxed',
          '[&_li]:my-1.5 [&_li]:leading-relaxed',
          // Inline code as a subtle chip: drop typography's literal backticks
          // and bold weight, and let long signatures wrap
          '[&_:not(pre)>code]:rounded [&_:not(pre)>code]:bg-muted [&_:not(pre)>code]:px-1 [&_:not(pre)>code]:py-0.5',
          '[&_:not(pre)>code]:text-[0.8em] [&_:not(pre)>code]:font-normal [&_:not(pre)>code]:break-words [&_:not(pre)>code]:box-decoration-clone',
          '[&_:not(pre)>code]:before:content-none [&_:not(pre)>code]:after:content-none',
          // Compact tables
          '[&_table]:text-xs',
        )}
      >
        <ReactMarkdown remarkPlugins={[remarkGfm]}>{content}</ReactMarkdown>
      </div>
    </ScrollArea>
  )
}
