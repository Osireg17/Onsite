import type { components } from './api-schema.gen'

declare const uuidBrand: unique symbol
export type UUID = string & { readonly [uuidBrand]: true }

type Schemas = components['schemas']

export type ProblemFile = Schemas['ProblemFile']
export type ProblemFileRole = ProblemFile['role']

export type TestCaseResult = Schemas['TestCaseResult']

export type SubmissionResult = Schemas['CreateSubmissionResponse']

export type RunTestsRequest = Omit<Schemas['RunTestsRequest'], 'problem_id'> & {
  problem_id: UUID
}
export type RunTestsResult = Schemas['RunTestsResponse']

/**
 * The subset of a graded result the results drawer renders. Both a persisted
 * submission (SubmissionResult) and an ephemeral run (RunTestsResult) satisfy
 * it, so the drawer can display either without caring which button produced it.
 */
export type TestRunResult = Pick<
  SubmissionResult,
  'status' | 'status_description' | 'passed' | 'cases'
>

export type HistoryItem = Schemas['HistoryItem']

export type ProblemDetail = Schemas['GetProblemResponse']

export type CandidateFile = Schemas['SubmissionFile']

export type SubmitCodeRequest = Omit<
  Schemas['CreateSubmissionRequest'],
  'problem_id'
> & { problem_id: UUID }

export type ListSubmissionsResponse = Schemas['ListSubmissionHistoryResponse']

export type Problem = Schemas['Problem']
export type ListProblemsResponse = Schemas['ListProblemsResponse']
