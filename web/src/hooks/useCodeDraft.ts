import { useEffect, useRef } from 'react'
import type { ProblemFile } from '@/lib/types'

// Draft key is scoped by Clerk user id *and* problem id so a shared machine
// cannot cross-load one candidate's work into another candidate's session.
const STORAGE_PREFIX = 'onsite-draft'
const SAVE_DEBOUNCE_MS = 500

function draftKey(userId: string, problemId: string): string {
  return `${STORAGE_PREFIX}:${userId}:${problemId}`
}

function starterPaths(files: ProblemFile[]): string[] {
  return files
    .filter((file) => file.role === 'starter')
    .map((file) => file.path)
}

// Only starter files are persisted — test/spec files are authoritative on the
// server and read-only in the editor (mirrors the handleRun filter in the route).
function starterContents(
  files: ProblemFile[],
  fileContents: Record<string, string>,
): Record<string, string> {
  const result: Record<string, string> = {}
  for (const path of starterPaths(files)) {
    result[path] = fileContents[path] ?? ''
  }
  return result
}

function serverContents(files: ProblemFile[]): Record<string, string> {
  return Object.fromEntries(files.map((file) => [file.path, file.content]))
}

/**
 * Validate a parsed draft against the problem's current starter paths. Returns
 * the draft only if it is a plain object whose keys exactly match the starter
 * paths and whose values are all strings; otherwise null. An inexact key set
 * means the problem's files changed (renamed/added/removed) since the draft was
 * written, so the draft is stale and must be discarded rather than partially
 * applied.
 */
export function sanitise(
  raw: unknown,
  paths: string[],
): Record<string, string> | null {
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) return null
  const entries = Object.entries(raw as Record<string, unknown>)
  if (entries.length !== paths.length) return null
  const expected = new Set(paths)
  const result: Record<string, string> = {}
  for (const [key, value] of entries) {
    if (!expected.has(key) || typeof value !== 'string') return null
    result[key] = value
  }
  return result
}

/**
 * Seed the editor's file contents. Overlays a valid saved draft on top of the
 * server starter content; falls back to the server content when no (valid)
 * draft exists or when userId is not yet known. Pure — used in a useState
 * initialiser.
 */
export function loadInitialContents(
  userId: string,
  problemId: string,
  files: ProblemFile[],
): Record<string, string> {
  const server = serverContents(files)
  if (!userId) return server
  try {
    const raw = localStorage.getItem(draftKey(userId, problemId))
    if (!raw) return server
    const parsed: unknown = JSON.parse(raw)
    const draft = sanitise(parsed, starterPaths(files))
    if (!draft) return server
    return { ...server, ...draft }
  } catch {
    return server
  }
}

function saveDraft(
  userId: string,
  problemId: string,
  starter: Record<string, string>,
): void {
  try {
    localStorage.setItem(draftKey(userId, problemId), JSON.stringify(starter))
  } catch {
    // Storage full/unavailable — the draft still lives in React state for this
    // session; dropping the persisted copy is the acceptable failure here.
  }
}

export function clearDraft(userId: string, problemId: string): void {
  if (!userId) return
  try {
    localStorage.removeItem(draftKey(userId, problemId))
  } catch {
    // no-op — see saveDraft.
  }
}

interface UseCodeDraftArgs {
  userId: string
  problemId: string
  files: ProblemFile[]
  fileContents: Record<string, string>
}

/**
 * Autosaves the candidate's starter-file drafts to localStorage so work
 * survives refresh, in-app navigation, and tab close.
 *
 * - Writes are debounced (~500ms) rather than per-keystroke.
 * - Two flush paths close the debounce gap: an unmount-flush (in-app
 *   navigation, where React tears down before the timer fires) and a
 *   beforeunload flush (hard refresh / tab close). Both are silent — there is
 *   no "unsaved changes" dialog; persistence is the safety net.
 * - The beforeunload listener is armed only while the draft differs from the
 *   server starter content, so an untouched workspace leaves cleanly.
 *
 * Returns `clearForPass`, which the caller invokes when a submission passes: it
 * removes the persisted draft and suppresses further autosave (so the flush
 * paths do not resurrect it) until the candidate edits again.
 */
export function useCodeDraft({
  userId,
  problemId,
  files,
  fileContents,
}: UseCodeDraftArgs): { clearForPass: () => void; flush: () => void } {
  const isDirty = files.some(
    (file) =>
      file.role === 'starter' && fileContents[file.path] !== file.content,
  )

  // Set true after a pass; reset the moment the candidate edits again. While
  // true, no path persists — otherwise the unmount/beforeunload flush would
  // rewrite the draft we just cleared.
  const suppressedRef = useRef(false)
  useEffect(() => {
    suppressedRef.current = false
  }, [fileContents])

  // A stable flush closure that always sees the latest values, so the
  // beforeunload/unmount effects can depend only on `isDirty` and not re-bind
  // on every keystroke. Updated in an effect (not during render) so the ref
  // holds the latest closure by the time any unload handler fires.
  const flushRef = useRef<() => void>(() => {})
  useEffect(() => {
    flushRef.current = () => {
      if (!userId || !isDirty || suppressedRef.current) return
      saveDraft(userId, problemId, starterContents(files, fileContents))
    }
  })

  // Debounced autosave.
  useEffect(() => {
    if (!userId || !isDirty) return
    const handle = setTimeout(() => {
      if (suppressedRef.current) return
      saveDraft(userId, problemId, starterContents(files, fileContents))
    }, SAVE_DEBOUNCE_MS)
    return () => clearTimeout(handle)
  }, [userId, problemId, files, fileContents, isDirty])

  // When the content matches the server starter there is nothing to persist, so
  // remove any stale entry — otherwise editing, then reverting exactly back to
  // the starter, would leave the earlier draft in storage and a later remount
  // would resurrect the reverted-away code. Clearing here (not in a debounce)
  // runs synchronously on the render that goes clean, so it also covers a
  // revert-then-immediately-navigate/refresh race.
  useEffect(() => {
    if (!userId || isDirty) return
    clearDraft(userId, problemId)
  }, [userId, problemId, isDirty])

  // Flush the last <500ms of edits on unmount — covers in-app navigation.
  useEffect(() => {
    return () => flushRef.current()
  }, [])

  // Flush on hard refresh / tab close. Armed only when dirty; flush-only, no dialog.
  useEffect(() => {
    if (!isDirty) return
    const handler = () => flushRef.current()
    window.addEventListener('beforeunload', handler)
    return () => window.removeEventListener('beforeunload', handler)
  }, [isDirty])

  return {
    flush: () => flushRef.current(),
    clearForPass: () => {
      suppressedRef.current = true
      clearDraft(userId, problemId)
    },
  }
}
