<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'

import gopherAdmin from '@/assets/brand/gopher-admin.png'
import { useAPI } from '@/shared/api/client'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'

const api = useAPI()
const session = useQuery({
  queryKey: ['admin-session'],
  queryFn: () => api.json<{ subject: string; roles: string[] }>('/api/v1/admin/session'),
})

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
        <span><i class="status-light status-light--ready"></i>KEYCLOAK / READY</span>
        <span><i class="status-light status-light--ready"></i>POSTGRES / READY</span>
        <span><i class="status-light status-light--ready"></i>MINIO / READY</span>
        <span><i class="status-light status-light--idle"></i>JUDGE0 / NEXT</span>
      </div>
    </BevelPanel>
  </div>
</template>
