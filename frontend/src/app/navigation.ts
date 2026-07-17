import type { ChromeIconName } from '@/shared/ui/chrome-icons'

export const platformRoutes = {
  dashboard: { name: 'dashboard', path: '/', title: 'Главная' },
  course: { name: 'course', path: '/course', title: 'Курс' },
  lesson: { name: 'lesson', path: '/course/lessons/:lessonSlug', title: 'Урок' },
  practicePrototype: {
    name: 'practice-prototype',
    path: '/practice/prototype',
    title: 'Практика',
  },
  projects: { name: 'projects', path: '/projects', title: 'Проекты' },
  project: { name: 'project', path: '/projects/:projectId', title: 'Проект' },
  projectSnapshot: {
    name: 'project-snapshot',
    path: '/projects/:projectId/snapshots/:snapshotId',
    title: 'Снимок проекта',
  },
  profile: { name: 'profile', path: '/profile', title: 'Профиль' },
  admin: { name: 'admin', path: '/admin', title: 'Админ' },
  adminComments: { name: 'admin-comments', path: '/admin/comments', title: 'Модерация' },
  adminProjects: { name: 'admin-projects', path: '/admin/projects', title: 'Импорт проектов' },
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
  { route: 'practicePrototype', label: 'Практика', icon: 'practice' },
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
  { route: 'practicePrototype', label: 'CODE LAB' },
  { route: 'projects', label: 'PROJECT FILES' },
] satisfies NavigationItem[]

export function routeLocation(route: PlatformRoute) {
  return { name: platformRoutes[route].name }
}

export function lessonLocation(lessonSlug: string) {
  return { name: platformRoutes.lesson.name, params: { lessonSlug } }
}

export function projectLocation(projectId: string) {
  return { name: platformRoutes.project.name, params: { projectId } }
}

export function projectSnapshotLocation(projectId: string, snapshotId: string) {
  return { name: platformRoutes.projectSnapshot.name, params: { projectId, snapshotId } }
}
