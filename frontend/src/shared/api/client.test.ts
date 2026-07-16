import { afterEach, describe, expect, it, vi } from 'vitest'

import { APIError, createAPIClient } from './client'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('createAPIClient', () => {
  it('adds the current bearer token without losing caller Headers', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    )
    vi.stubGlobal('fetch', fetchMock)
    const accessToken = vi.fn().mockResolvedValue('current-token')
    const client = createAPIClient(accessToken)

    await expect(
      client.json('/api/v1/probe', {
        method: 'POST',
        headers: new Headers({ Authorization: 'Bearer stale-token', 'X-Probe': 'present' }),
      }),
    ).resolves.toEqual({ ok: true })

    expect(accessToken).toHaveBeenCalledOnce()
    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    const headers = new Headers(init.headers)
    expect(path).toBe('/api/v1/probe')
    expect(init.method).toBe('POST')
    expect(headers.get('Authorization')).toBe('Bearer current-token')
    expect(headers.get('X-Probe')).toBe('present')
  })

  it.each([
    {
      name: 'detail',
      response: () =>
        Response.json(
          { title: 'Ошибка', detail: 'Точное описание', code: 'lesson_revision_conflict' },
          { status: 409 },
        ),
      message: 'Точное описание',
      code: 'lesson_revision_conflict',
    },
    {
      name: 'title',
      response: () => Response.json({ title: 'Доступ запрещён' }, { status: 403 }),
      message: 'Доступ запрещён',
      code: undefined,
    },
    {
      name: 'non-json fallback',
      response: () => new Response('proxy unavailable', { status: 502 }),
      message: 'API request failed with status 502',
      code: undefined,
    },
  ])('maps $name errors to APIError', async ({ response, message, code }) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response()))
    const client = createAPIClient(async () => 'token')

    const error = await client.json('/api/v1/probe').catch((caught: unknown) => caught)

    expect(error).toBeInstanceOf(APIError)
    expect(error).toMatchObject({ status: response().status, message, code })
  })

  it('returns blobs and propagates the request cancellation signal', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(new TextEncoder().encode('avatar'), {
        status: 200,
        headers: { 'Content-Type': 'image/png' },
      }),
    )
    vi.stubGlobal('fetch', fetchMock)
    const client = createAPIClient(async () => 'token')
    const controller = new AbortController()

    const blob = await client.blob('/api/v1/profile/avatar', { signal: controller.signal })

    expect(blob.type).toBe('image/png')
    expect(await blob.text()).toBe('avatar')
    const init = fetchMock.mock.calls[0]?.[1] as RequestInit
    expect(init.signal).toBe(controller.signal)
  })

  it('does not call fetch when token acquisition fails', async () => {
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    const client = createAPIClient(async () => {
      throw new Error('refresh failed')
    })

    await expect(client.json('/api/v1/profile')).rejects.toThrow('refresh failed')
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
