export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

export class ApiNetworkError extends Error {
  constructor(cause: TypeError) {
    super('Network request failed', { cause })
    this.name = 'ApiNetworkError'
  }
}
