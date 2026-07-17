import { createMemoryHistory, createRouter } from 'vue-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { keycloak, KeycloakMock } = vi.hoisted(() => {
  const keycloak = {
    authenticated: false,
    token: undefined as string | undefined,
    tokenParsed: undefined as
      | {
          sub?: string
          name?: string
          preferred_username?: string
          realm_access?: { roles?: string[] }
        }
      | undefined,
    init: vi.fn(),
    login: vi.fn(),
    logout: vi.fn(),
    updateToken: vi.fn(),
    onAuthRefreshSuccess: undefined as (() => void) | undefined,
    onAuthLogout: undefined as (() => void) | undefined,
    onTokenExpired: undefined as (() => void) | undefined,
  }

  const KeycloakMock = vi.fn(function KeycloakMock() {
    return keycloak
  })

  return { keycloak, KeycloakMock }
})

vi.mock('keycloak-js', () => ({ default: KeycloakMock }))

import { createAuthClient, installAuthGuard } from './auth'

beforeEach(() => {
  vi.clearAllMocks()
  keycloak.authenticated = false
  keycloak.token = undefined
  keycloak.tokenParsed = undefined
  keycloak.onAuthRefreshSuccess = undefined
  keycloak.onAuthLogout = undefined
  keycloak.onTokenExpired = undefined
})

describe('auth client', () => {
  it('initializes PKCE and exposes only supported application roles', async () => {
    keycloak.authenticated = true
    keycloak.tokenParsed = {
      sub: 'student-sub',
      preferred_username: 'student',
      realm_access: { roles: ['offline_access', 'student', 'admin'] },
    }
    keycloak.init.mockResolvedValue(true)

    const auth = createAuthClient()
    await auth.initialize()

    expect(KeycloakMock).toHaveBeenCalledWith({
      url: 'http://keycloak.localhost:18081',
      realm: 'platform',
      clientId: 'platform-web',
    })
    expect(keycloak.init).toHaveBeenCalledWith({
      onLoad: 'login-required',
      pkceMethod: 'S256',
      checkLoginIframe: false,
    })
    expect(auth.state).toMatchObject({
      ready: true,
      authenticated: true,
      subject: 'student-sub',
      displayName: 'student',
      roles: ['student', 'admin'],
    })
    expect(auth.hasRole('admin')).toBe(true)
    expect(auth.hasRole('offline_access')).toBe(false)
  })

  it('starts login when the session is not authenticated', async () => {
    keycloak.init.mockResolvedValue(false)
    keycloak.login.mockResolvedValue(undefined)

    const auth = createAuthClient()
    await auth.initialize()

    expect(keycloak.login).toHaveBeenCalledWith({ redirectUri: window.location.href })
    expect(auth.state.ready).toBe(false)
  })

  it('installs refresh callbacks before initialization so the adapter can arm token expiry', async () => {
    keycloak.authenticated = true
    keycloak.token = 'access-token'
    keycloak.init.mockImplementation(async () => {
      expect(keycloak.onAuthRefreshSuccess).toEqual(expect.any(Function))
      expect(keycloak.onAuthLogout).toEqual(expect.any(Function))
      expect(keycloak.onTokenExpired).toEqual(expect.any(Function))
      return true
    })

    const auth = createAuthClient()
    await auth.initialize()

    expect(auth.state.ready).toBe(true)
  })

  it('surfaces initialization errors instead of exposing the application shell', async () => {
    keycloak.init.mockRejectedValue(new Error('issuer unavailable'))

    const auth = createAuthClient()
    await auth.initialize()

    expect(auth.state.ready).toBe(false)
    expect(auth.state.error).toBe('issuer unavailable')
  })

  it('refreshes and returns the current access token', async () => {
    keycloak.authenticated = true
    keycloak.token = 'fresh-token'
    keycloak.tokenParsed = { sub: 'student-sub', name: 'Student User' }
    keycloak.updateToken.mockResolvedValue(true)

    const auth = createAuthClient()

    await expect(auth.accessToken()).resolves.toBe('fresh-token')
    expect(keycloak.updateToken).toHaveBeenCalledWith(30)
    expect(auth.state.displayName).toBe('Student User')
  })

  it('starts login instead of issuing a token for an unauthenticated session', async () => {
    keycloak.login.mockResolvedValue(undefined)

    const auth = createAuthClient()

    await expect(auth.accessToken()).rejects.toThrow('Authentication redirect started')
    expect(keycloak.login).toHaveBeenCalledWith({ redirectUri: window.location.href })
    expect(keycloak.updateToken).not.toHaveBeenCalled()
  })

  it('keeps the browser session in place when an automatic refresh fails transiently', async () => {
    keycloak.authenticated = true
    keycloak.init.mockResolvedValue(true)
    keycloak.updateToken.mockRejectedValue(new Error('issuer temporarily unavailable'))

    const auth = createAuthClient()
    await auth.initialize()
    keycloak.onTokenExpired?.()

    await vi.waitFor(() => expect(keycloak.updateToken).toHaveBeenCalledWith(30))
    expect(keycloak.login).not.toHaveBeenCalled()
    expect(auth.state.authenticated).toBe(true)
  })

  it('does not return an empty token after a successful refresh call', async () => {
    keycloak.authenticated = true
    keycloak.updateToken.mockResolvedValue(false)

    const auth = createAuthClient()

    await expect(auth.accessToken()).rejects.toThrow('Access token is unavailable')
  })

  it('uses an origin-scoped redirect when logging out', async () => {
    keycloak.logout.mockResolvedValue(undefined)

    const auth = createAuthClient()
    await auth.logout()

    expect(keycloak.logout).toHaveBeenCalledWith({ redirectUri: window.location.origin })
  })
})

describe('admin route guard', () => {
  it.each([
    { isAdmin: false, expectedRoute: 'dashboard' },
    { isAdmin: true, expectedRoute: 'admin' },
  ])('routes an admin=$isAdmin session to $expectedRoute', async ({ isAdmin, expectedRoute }) => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { name: 'dashboard', path: '/', component: { template: '<div />' } },
        { name: 'admin', path: '/admin', meta: { admin: true }, component: { template: '<div />' } },
      ],
    })
    installAuthGuard(router, {
      state: {
        ready: true,
        error: '',
        authenticated: true,
        subject: 'subject',
        displayName: 'User',
        roles: isAdmin ? ['admin'] : ['student'],
      },
      initialize: async () => {},
      accessToken: async () => 'token',
      login: async () => {},
      logout: async () => {},
      hasRole: () => isAdmin,
    })

    await router.push('/admin')

    expect(router.currentRoute.value.name).toBe(expectedRoute)
  })
})
