import type { components } from './api-schema.gen'

export type UUID = `${string}-${string}-${string}-${string}-${string}`

type Schemas = components['schemas']

export type ProblemFile = Schemas['ProblemFile']
export type ProblemFileRole = ProblemFile['role']

export type TestCaseResult = Schemas['TestCaseResult']

export type SubmissionResult = Schemas['CreateSubmissionResponse']

export type RunTestsRequest = Schemas['RunTestsRequest']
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

export type SubmitCodeRequest = Schemas['CreateSubmissionRequest']

export type ListSubmissionsResponse = Schemas['ListSubmissionHistoryResponse']

export type Problem = Schemas['Problem']
export type ListProblemsResponse = Schemas['ListProblemsResponse']
