import Keycloak, { type KeycloakTokenParsed } from 'keycloak-js'
import { inject, reactive, readonly, type InjectionKey } from 'vue'
import type { Router } from 'vue-router'

type PlatformToken = KeycloakTokenParsed & {
  name?: string
  preferred_username?: string
  realm_access?: { roles?: string[] }
}

export type AuthState = {
  ready: boolean
  error: string
  authenticated: boolean
  subject: string
  displayName: string
  roles: readonly string[]
}

export type AuthClient = {
  state: Readonly<AuthState>
  initialize: () => Promise<void>
  accessToken: () => Promise<string>
  login: () => Promise<void>
  logout: () => Promise<void>
  hasRole: (role: string) => boolean
}

export const authKey: InjectionKey<AuthClient> = Symbol('platform-auth')

export function createAuthClient(): AuthClient {
  const keycloak = new Keycloak({
    url: import.meta.env.VITE_OIDC_URL ?? 'http://keycloak.localhost:18081',
    realm: import.meta.env.VITE_OIDC_REALM ?? 'platform',
    clientId: import.meta.env.VITE_OIDC_CLIENT_ID ?? 'platform-web',
  })
  const state = reactive<AuthState>({
    ready: false,
    error: '',
    authenticated: false,
    subject: '',
    displayName: '',
    roles: [],
  })

  function synchronize() {
    const token = keycloak.tokenParsed as PlatformToken | undefined
    state.authenticated = Boolean(keycloak.authenticated)
    state.subject = token?.sub ?? ''
    state.displayName = token?.name ?? token?.preferred_username ?? 'Пользователь'
    state.roles = (token?.realm_access?.roles ?? []).filter((role) => role === 'student' || role === 'admin')
  }

  async function login() {
    await keycloak.login({ redirectUri: window.location.href })
  }

  async function refreshAccessToken() {
    await keycloak.updateToken(30)
    synchronize()
  }

  async function initialize() {
    try {
      keycloak.onAuthRefreshSuccess = synchronize
      keycloak.onAuthLogout = synchronize
      keycloak.onTokenExpired = () => {
        // A transient identity-provider outage must not discard a still-valid
        // browser session. The next authenticated request retries the refresh;
        // keycloak-js itself clears the session and starts login on invalid_grant.
        void refreshAccessToken().catch(() => {})
      }
      const authenticated = await keycloak.init({
        onLoad: 'login-required',
        pkceMethod: 'S256',
        checkLoginIframe: false,
      })
      if (!authenticated) {
        await login()
        return
      }
      synchronize()
      state.ready = true
    } catch (error) {
      state.error = error instanceof Error ? error.message : 'Не удалось открыть защищённую сессию.'
      state.ready = false
    }
  }

  async function accessToken() {
    if (!keycloak.authenticated) {
      await login()
      throw new Error('Authentication redirect started')
    }
    await refreshAccessToken()
    if (!keycloak.token) {
      throw new Error('Access token is unavailable')
    }
    return keycloak.token
  }

  return {
    state: readonly(state),
    initialize,
    accessToken,
    login,
    logout: async () => {
      await keycloak.logout({ redirectUri: window.location.origin })
    },
    hasRole: (role) => state.roles.includes(role),
  }
}

export function installAuthGuard(router: Router, auth: AuthClient) {
  router.beforeEach((to) => {
    if (to.meta.admin && !auth.hasRole('admin')) {
      return { name: 'dashboard' }
    }
    return true
  })
}

export function useAuth() {
  const auth = inject(authKey)
  if (!auth) throw new Error('Auth client was not provided')
  return auth
}
