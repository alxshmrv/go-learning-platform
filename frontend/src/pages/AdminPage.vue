<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'

import gopherAdmin from '@/assets/brand/gopher-admin.png'
import { useAPI } from '@/shared/api/client'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'

const api = useAPI()
const session = useQuery({
  queryKey: ['admin-session'],
  queryFn: () => api.json<{ subject: string; roles: string[] }>('/api/v1/admin/session'),
})
const readiness = useQuery({
  queryKey: ['platform-readiness'],
  queryFn: () => api.json<{ status: string }>('/health/ready'),
  retry: false,
})

const integrationStatuses = computed(() => [
  {
    label: 'SESSION POLICY',
    state: session.isSuccess.value ? 'VERIFIED' : session.isError.value ? 'FAILED' : 'CHECKING',
    tone: session.isSuccess.value ? 'ready' : session.isError.value ? 'error' : 'idle',
  },
  {
    label: 'API DEPENDENCIES',
    state: readiness.isSuccess.value ? 'READY' : readiness.isError.value ? 'UNAVAILABLE' : 'CHECKING',
    tone: readiness.isSuccess.value ? 'ready' : readiness.isError.value ? 'error' : 'idle',
  },
  { label: 'JUDGE0', state: 'NOT CONNECTED', tone: 'idle' },
])

const sections = [
  { icon: '≡', name: 'Дерево курса', detail: 'Разделы, модули и уроки' },
  { icon: '>_', name: 'Задания', detail: 'Starter files и проверки' },
  { icon: '▦', name: 'Проекты', detail: 'GitHub и ZIP snapshots' },
  { icon: '●', name: 'Пользователи', detail: 'Профили и прогресс' },
  { icon: '⌁', name: 'Комментарии', detail: 'Модерация обсуждений' },
]
</script>

<template>
  <div class="content-page">
    <header class="page-title-plate page-title-plate--admin page-title-plate--with-mascot">
      <div>
        <p class="eyebrow">ADMIN CONSOLE // PROTECTED</p>
        <h1>Управление платформой</h1>
        <p>Доступ подтверждается браузерным guard и независимой admin policy в API.</p>
      </div>
      <img class="page-mascot page-mascot--admin" :src="gopherAdmin" alt="" aria-hidden="true" />
      <span class="admin-badge">ADMIN</span>
    </header>

    <BevelPanel tone="light">
      <PanelHeader
        label="Модули управления"
        icon="◆"
        :meta="session.isSuccess.value ? 'Access verified' : 'Checking policy'"
      />
      <div class="admin-grid">
        <button v-for="section in sections" :key="section.name" type="button" disabled>
          <span aria-hidden="true">{{ section.icon }}</span>
          <strong>{{ section.name }}</strong>
          <small>{{ section.detail }}</small>
          <i aria-hidden="true">›</i>
        </button>
      </div>
    </BevelPanel>

    <BevelPanel tone="inset">
      <PanelHeader label="Статус интеграций" icon="i" />
      <div class="integration-strip">
        <span v-for="integration in integrationStatuses" :key="integration.label">
          <i class="status-light" :class="`status-light--${integration.tone}`"></i>
          {{ integration.label }} / {{ integration.state }}
        </span>
      </div>
    </BevelPanel>
  </div>
</template>
