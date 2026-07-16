import type { ChromeIconName } from '@/shared/ui/chrome-icons'

export const platformRoutes = {
  dashboard: { name: 'dashboard', path: '/', title: 'Главная' },
  course: { name: 'course', path: '/course', title: 'Курс' },
  lessonPrototype: {
    name: 'lesson-prototype',
    path: '/course/lessons/prototype',
    title: 'Практика',
  },
  projects: { name: 'projects', path: '/projects', title: 'Проекты' },
  profile: { name: 'profile', path: '/profile', title: 'Профиль' },
  admin: { name: 'admin', path: '/admin', title: 'Админ' },
  notFound: { name: 'not-found', path: '/:pathMatch(.*)*', title: 'Не найдено' },
} as const

export type PlatformRoute = keyof typeof platformRoutes

type PrimaryNavigationItem = {
  route: PlatformRoute
  label: string
  icon: ChromeIconName
  admin?: boolean
}

type NavigationItem = {
  route: PlatformRoute
  label: string
}

export const primaryNavigation = [
  { route: 'dashboard', label: 'Главная', icon: 'home' },
  { route: 'course', label: 'Курс', icon: 'course' },
  { route: 'lessonPrototype', label: 'Практика', icon: 'practice' },
  { route: 'projects', label: 'Проекты', icon: 'projects' },
  { route: 'admin', label: 'Админ', icon: 'admin', admin: true },
] satisfies PrimaryNavigationItem[]

export const secondaryNavigation = [
  { route: 'course', label: 'Маршрут' },
  { route: 'dashboard', label: 'Активность' },
  { route: 'projects', label: 'Библиотека' },
  { route: 'profile', label: 'Профиль' },
] satisfies NavigationItem[]

export const utilityNavigation = [
  { route: 'course', label: 'КАРТА КУРСА' },
  { route: 'lessonPrototype', label: 'CODE LAB' },
  { route: 'projects', label: 'PROJECT FILES' },
] satisfies NavigationItem[]

export function routeLocation(route: PlatformRoute) {
  return { name: platformRoutes[route].name }
}
