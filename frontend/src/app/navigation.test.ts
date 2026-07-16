import { describe, expect, it } from 'vitest'

import {
  platformRoutes,
  primaryNavigation,
  routeLocation,
  secondaryNavigation,
  utilityNavigation,
} from './navigation'

describe('platform navigation catalog', () => {
  it('keeps route names and paths unique', () => {
    const routes = Object.values(platformRoutes)

    expect(new Set(routes.map((route) => route.name)).size).toBe(routes.length)
    expect(new Set(routes.map((route) => route.path)).size).toBe(routes.length)
  })

  it('only exposes catalog routes from navigation groups', () => {
    const navigation = [...primaryNavigation, ...secondaryNavigation, ...utilityNavigation]

    for (const item of navigation) {
      expect(routeLocation(item.route)).toEqual({ name: platformRoutes[item.route].name })
    }
  })
})
