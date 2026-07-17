<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'

import gopherHeader from '@/assets/brand/gopher-header.png'
import { useAuth } from '@/app/auth'
import {
  primaryNavigation,
  routeLocation,
  secondaryNavigation,
  utilityNavigation,
} from '@/app/navigation'
import { useProfile } from '@/features/profile/api'
import { useLearningActivityHeartbeat } from '@/features/progress/activity'
import ChromeIcon from '@/shared/ui/ChromeIcon.vue'
import GoWordmark from '@/shared/ui/GoWordmark.vue'
import StatusLight from '@/shared/ui/StatusLight.vue'

const route = useRoute()
const auth = useAuth()
const profile = useProfile()
useLearningActivityHeartbeat()
const displayName = computed(() => profile.data.value?.displayName || auth.state.displayName)

const primaryLinks = computed(() =>
  primaryNavigation.filter((link) => !link.admin || auth.hasRole('admin')),
)
const currentSection = computed(() => String(route.meta.title ?? 'Платформа'))
</script>

<template>
  <a class="skip-link" href="#main-content">К содержимому</a>

  <div class="site-frame">
    <header class="masthead" aria-label="Шапка платформы">
      <RouterLink :to="routeLocation('dashboard')" class="brand-lockup" aria-label="Go Backend — на главную">
        <GoWordmark decorative descriptor="BACKEND" size="compact" />
        <div class="brand-copy">
          <p class="brand-kicker">УЧЕБНАЯ СИСТЕМА // 01</p>
          <p class="brand-subline">LANGUAGE CONSOLE</p>
        </div>
        <img class="masthead-gopher" :src="gopherHeader" alt="" aria-hidden="true" />
      </RouterLink>

      <div class="system-readout" aria-label="Состояние сессии">
        <StatusLight />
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
          <RouterLink
            v-for="link in primaryLinks"
            :key="link.route"
            :to="routeLocation(link.route)"
            class="primary-link"
          >
            <ChromeIcon class="nav-glyph" :name="link.icon" size="xs" />
            {{ link.label }}
          </RouterLink>
        </div>
      </nav>

      <nav class="secondary-nav" aria-label="Дополнительная навигация">
        <span class="secondary-title">{{ currentSection }}</span>
        <div class="secondary-links">
          <RouterLink
            v-for="link in secondaryNavigation"
            :key="link.label"
            :to="routeLocation(link.route)"
          >
            {{ link.label }}
          </RouterLink>
        </div>
      </nav>

      <div class="utility-rail" aria-label="Быстрые разделы">
        <RouterLink
          v-for="link in utilityNavigation"
          :key="link.label"
          :to="routeLocation(link.route)"
        >
          {{ link.label }}
        </RouterLink>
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
          <StatusLight />
          <span>Content spine v0.3</span>
        </div>
      </footer>
    </div>
  </div>
</template>
