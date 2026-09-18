import type { components } from './api-schema.gen'

export type UUID = `${string}-${string}-${string}-${string}-${string}`

type Schemas = components['schemas']

export type ProblemFile = Schemas['ProblemFile']
export type ProblemFileRole = ProblemFile['role']

export type TestCaseResult = Schemas['TestCaseResult']

export type SubmissionResult = Schemas['CreateSubmissionResponse']

export type HistoryItem = Schemas['HistoryItem']

export type ProblemDetail = Schemas['GetProblemResponse']

export type CandidateFile = Schemas['SubmissionFile']

export type SubmitCodeRequest = Schemas['CreateSubmissionRequest']

export type ListSubmissionsResponse = Schemas['ListSubmissionHistoryResponse']

export type Problem = Schemas['Problem']
export type ListProblemsResponse = Schemas['ListProblemsResponse']
