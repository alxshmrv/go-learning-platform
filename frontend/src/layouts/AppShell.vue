<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'

import gopherHeader from '@/assets/brand/gopher-header.png'
import { useAuth } from '@/app/auth'
import { useProfile } from '@/features/profile/api'
import GoWordmark from '@/shared/ui/GoWordmark.vue'

const route = useRoute()
const auth = useAuth()
const profile = useProfile()
const displayName = computed(() => profile.data.value?.displayName || auth.state.displayName)

const allPrimaryLinks = [
  { to: '/', label: 'Главная', glyph: '⌂' },
  { to: '/course', label: 'Курс', glyph: '≡' },
  { to: '/course/lessons/prototype', label: 'Практика', glyph: '>_' },
  { to: '/projects', label: 'Проекты', glyph: '▦' },
  { to: '/admin', label: 'Админ', glyph: '◆', admin: true },
]
const primaryLinks = computed(() => allPrimaryLinks.filter((link) => !link.admin || auth.hasRole('admin')))

const secondaryLinks = [
  { to: '/course', label: 'Маршрут' },
  { to: '/', label: 'Активность' },
  { to: '/projects', label: 'Библиотека' },
  { to: '/profile', label: 'Профиль' },
]

const currentSection = computed(
  () => primaryLinks.value.find((link) => route.path === link.to)?.label ?? 'Платформа',
)
</script>

<template>
  <a class="skip-link" href="#main-content">К содержимому</a>

  <div class="site-frame">
    <header class="masthead" aria-label="Шапка платформы">
      <RouterLink to="/" class="brand-lockup" aria-label="Go Backend — на главную">
        <GoWordmark decorative descriptor="BACKEND" size="compact" />
        <div class="brand-copy">
          <p class="brand-kicker">УЧЕБНАЯ СИСТЕМА // 01</p>
          <p class="brand-subline">LANGUAGE CONSOLE</p>
        </div>
        <img class="masthead-gopher" :src="gopherHeader" alt="" aria-hidden="true" />
      </RouterLink>

      <div class="system-readout" aria-label="Состояние сессии">
        <span class="status-light" aria-hidden="true"></span>
        <span>{{ displayName }}</span>
        <span class="readout-divider" aria-hidden="true"></span>
        <span>{{ auth.hasRole('admin') ? 'ADMIN' : 'STUDENT' }}</span>
        <button type="button" @click="auth.logout">ВЫЙТИ</button>
      </div>
    </header>

    <div class="console-shell">
      <nav class="primary-nav" aria-label="Основная навигация">
        <div class="nav-model" aria-hidden="true">PLATFORM / 01</div>
        <div class="primary-links">
          <RouterLink v-for="link in primaryLinks" :key="link.to" :to="link.to" class="primary-link">
            <span class="nav-glyph" aria-hidden="true">{{ link.glyph }}</span>
            {{ link.label }}
          </RouterLink>
        </div>
      </nav>

      <nav class="secondary-nav" aria-label="Дополнительная навигация">
        <span class="secondary-title">{{ currentSection }}</span>
        <div class="secondary-links">
          <RouterLink v-for="link in secondaryLinks" :key="link.label" :to="link.to">
            {{ link.label }}
          </RouterLink>
        </div>
      </nav>

      <div class="utility-rail" aria-label="Быстрые разделы">
        <RouterLink to="/course">КАРТА КУРСА</RouterLink>
        <RouterLink to="/course/lessons/prototype">CODE LAB</RouterLink>
        <RouterLink to="/projects">PROJECT FILES</RouterLink>
      </div>

      <main id="main-content" class="main-stage" tabindex="-1">
        <RouterView v-slot="{ Component }">
          <Transition name="route" mode="out-in">
            <component :is="Component" />
          </Transition>
        </RouterView>
      </main>

      <footer class="footer-bar">
        <div class="footer-brand">
          <GoWordmark decorative descriptor="BACKEND" size="compact" />
          <div>
            <span>Закрытая учебная платформа · неофициальный образовательный проект</span>
            <small>
              Go gopher —
              <a href="https://go.dev/blog/gopher" target="_blank" rel="noreferrer">Renee French</a>,
              <a href="https://creativecommons.org/licenses/by/4.0/" target="_blank" rel="noreferrer">CC BY 4.0</a>
              · Go is a trademark of Google
            </small>
          </div>
        </div>
        <div class="footer-status">
          <span>API</span>
          <span class="status-light" aria-hidden="true"></span>
          <span>Foundation v0.2</span>
        </div>
      </footer>
    </div>
  </div>
</template>
