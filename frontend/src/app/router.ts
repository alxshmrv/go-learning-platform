import { createRouter, createWebHistory } from 'vue-router'

import DashboardPage from '@/pages/DashboardPage.vue'

import { platformRoutes } from './navigation'

export function createPlatformRouter() {
  const router = createRouter({
    history: createWebHistory(),
    scrollBehavior: () => ({ top: 0 }),
    routes: [
      {
        ...platformRoutes.dashboard,
        component: DashboardPage,
        meta: { title: platformRoutes.dashboard.title },
      },
      {
        ...platformRoutes.course,
        component: () => import('@/pages/CoursePage.vue'),
        meta: { title: platformRoutes.course.title },
      },
      {
        ...platformRoutes.lesson,
        component: () => import('@/pages/LessonPage.vue'),
        meta: { title: platformRoutes.lesson.title },
      },
      {
        ...platformRoutes.practicePrototype,
        component: () => import('@/pages/LessonPrototypePage.vue'),
        meta: { title: platformRoutes.practicePrototype.title },
      },
      {
        ...platformRoutes.projects,
        component: () => import('@/pages/ProjectsPage.vue'),
        meta: { title: platformRoutes.projects.title },
      },
      {
        ...platformRoutes.projectSnapshot,
        component: () => import('@/pages/ProjectPage.vue'),
        meta: { title: platformRoutes.projectSnapshot.title },
      },
      {
        ...platformRoutes.project,
        component: () => import('@/pages/ProjectPage.vue'),
        meta: { title: platformRoutes.project.title },
      },
      {
        ...platformRoutes.profile,
        component: () => import('@/pages/ProfilePage.vue'),
        meta: { title: platformRoutes.profile.title },
      },
      {
        ...platformRoutes.admin,
        component: () => import('@/pages/AdminPage.vue'),
        meta: { title: platformRoutes.admin.title, admin: true },
      },
      {
        ...platformRoutes.adminComments,
        component: () => import('@/pages/AdminCommentsPage.vue'),
        meta: { title: platformRoutes.adminComments.title, admin: true },
      },
      {
        ...platformRoutes.adminProjects,
        component: () => import('@/pages/AdminProjectsPage.vue'),
        meta: { title: platformRoutes.adminProjects.title, admin: true },
      },
      {
        ...platformRoutes.notFound,
        component: () => import('@/pages/NotFoundPage.vue'),
        meta: { title: platformRoutes.notFound.title },
      },
    ],
  })

  router.afterEach((to) => {
    document.title = `${String(to.meta.title ?? 'Платформа')} — Go Backend`
  })

  return router
}
