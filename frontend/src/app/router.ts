import { createRouter, createWebHistory } from 'vue-router'

import DashboardPage from '@/pages/DashboardPage.vue'

export function createPlatformRouter() {
  const router = createRouter({
    history: createWebHistory(),
    scrollBehavior: () => ({ top: 0 }),
    routes: [
    {
      path: '/',
      name: 'dashboard',
      component: DashboardPage,
      meta: { title: 'Главная' },
    },
    {
      path: '/course',
      name: 'course',
      component: () => import('@/pages/CoursePage.vue'),
      meta: { title: 'Курс' },
    },
    {
      path: '/course/lessons/prototype',
      name: 'lesson-prototype',
      component: () => import('@/pages/LessonPrototypePage.vue'),
      meta: { title: 'Практика' },
    },
    {
      path: '/projects',
      name: 'projects',
      component: () => import('@/pages/ProjectsPage.vue'),
      meta: { title: 'Проекты' },
    },
    {
      path: '/profile',
      name: 'profile',
      component: () => import('@/pages/ProfilePage.vue'),
      meta: { title: 'Профиль' },
    },
    {
      path: '/admin',
      name: 'admin',
      component: () => import('@/pages/AdminPage.vue'),
      meta: { title: 'Админ', admin: true },
    },
    {
      path: '/:pathMatch(.*)*',
      name: 'not-found',
      component: () => import('@/pages/NotFoundPage.vue'),
      meta: { title: 'Не найдено' },
    },
    ],
  })

  router.afterEach((to) => {
    document.title = `${String(to.meta.title ?? 'Платформа')} — Go Backend`
  })

  return router
}
