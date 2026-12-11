export type ApiEnvelope<T> = {
  code: number
  msg: string
  data: T
  error?: string
}

export class ApiError extends Error {
  code: number
  error?: string

  constructor(message: string, code: number, error?: string) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.error = error
  }
}

type RequestOptions = Omit<RequestInit, 'body'> & {
  body?: unknown
}

export async function apiRequest<T>(
  path: string,
  options: RequestOptions = {}
): Promise<T> {
  const { body, headers, ...rest } = options
  const init: RequestInit = {
    ...rest,
    headers: {
      Accept: 'application/json',
      ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
      ...headers,
    },
  }
  if (body !== undefined) {
    init.body = JSON.stringify(body)
  }

  const res = await fetch(path, init)
  if (res.status === 204) {
    return undefined as T
  }

  const text = await res.text()
  if (!text) {
    if (!res.ok) {
      throw new ApiError(res.statusText || 'request failed', res.status)
    }
    return undefined as T
  }

  let json: ApiEnvelope<T>
  try {
    json = JSON.parse(text) as ApiEnvelope<T>
  } catch {
    throw new ApiError('invalid JSON response', res.status)
  }

  if (json.code !== 200) {
    throw new ApiError(json.msg || 'request failed', json.code, json.error)
  }
  return json.data
}
