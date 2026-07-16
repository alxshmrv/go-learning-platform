import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { platformRoutes } from './navigation'
import { createPlatformRouter } from './router'

beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('platform router', () => {
  it('registers the named route catalog and protects the admin route metadata', () => {
    const router = createPlatformRouter()
    const registeredRoutes = new Map(router.getRoutes().map((route) => [route.name, route]))

    for (const route of Object.values(platformRoutes)) {
      expect(registeredRoutes.get(route.name)?.path).toBe(route.path)
    }
    expect(registeredRoutes.get(platformRoutes.admin.name)?.meta.admin).toBe(true)
  })

  it('publishes the current route title for browser navigation', async () => {
    const router = createPlatformRouter()

    await router.push(platformRoutes.profile.path)

    expect(document.title).toBe('Профиль — Go Backend')
  })
})
