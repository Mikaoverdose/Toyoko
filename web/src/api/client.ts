export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function throwIfFailed(response: Response) {
  if (response.ok) return
  const body: unknown = await response.json().catch(() => null)
  const message = body && typeof body === 'object' && 'error' in body && typeof body.error === 'string'
    ? body.error
    : `Request failed (${response.status})`
  throw new ApiError(response.status, message)
}

// Fetches JSON from the Toyoko API. Throws ApiError on non-2xx so TanStack
// Query sees the failure, and passes `signal` so cancelled queries abort.
export async function fetchJson<T>(path: string, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, { signal, headers: { Accept: 'application/json' } })
  await throwIfFailed(response)
  return response.json() as Promise<T>
}

// Sends a request that answers with no body (e.g. 204 from a container
// action). Throws ApiError on non-2xx so mutations see the failure.
export async function send(method: 'POST' | 'DELETE', path: string): Promise<void> {
  await throwIfFailed(await fetch(path, { method, headers: { Accept: 'application/json' } }))
}

// Sends a request, with a JSON body if there is one, that answers with JSON
// or with nothing (204).
export async function sendJson<T>(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
  const response = await fetch(path, {
    method,
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  await throwIfFailed(response)
  return (response.status === 204 ? undefined : await response.json()) as T
}
