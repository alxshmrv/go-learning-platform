import { inject, type InjectionKey } from 'vue'

export class APIError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message)
  }
}

export type APIClient = {
  json: <T>(path: string, init?: RequestInit) => Promise<T>
  blob: (path: string, init?: RequestInit) => Promise<Blob>
}

export const apiKey: InjectionKey<APIClient> = Symbol('platform-api')

export function createAPIClient(accessToken: () => Promise<string>): APIClient {
  async function request(path: string, init: RequestInit = {}) {
    const token = await accessToken()
    const headers = new Headers(init.headers)
    headers.set('Authorization', `Bearer ${token}`)
    const response = await fetch(path, {
      ...init,
      headers,
    })
    if (!response.ok) {
      let message = `API request failed with status ${response.status}`
      try {
        const problem = (await response.json()) as { detail?: string; title?: string }
        message = problem.detail || problem.title || message
      } catch {
        // Preserve the status-based fallback for non-JSON proxy failures.
      }
      throw new APIError(response.status, message)
    }
    return response
  }

  return {
    json: async <T>(path: string, init?: RequestInit) => {
      const response = await request(path, init)
      return (await response.json()) as T
    },
    blob: async (path: string, init?: RequestInit) => (await request(path, init)).blob(),
  }
}

export function useAPI() {
  const api = inject(apiKey)
  if (!api) throw new Error('API client was not provided')
  return api
}
