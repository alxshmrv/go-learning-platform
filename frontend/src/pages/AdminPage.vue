<script setup lang="ts">
import { computed } from 'vue'

import gopherAdmin from '@/assets/brand/gopher-admin.png'
import { useAdminSession, usePlatformReadiness } from '@/features/admin/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import ChromeIcon from '@/shared/ui/ChromeIcon.vue'
import type { ChromeIconName } from '@/shared/ui/chrome-icons'
import ForwardCue from '@/shared/ui/ForwardCue.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import StatusLight from '@/shared/ui/StatusLight.vue'

const session = useAdminSession()
const readiness = usePlatformReadiness()

const integrationStatuses = computed<
  Array<{ label: string; state: string; tone: 'ready' | 'idle' | 'error' }>
>(() => [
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

const sections: Array<{ icon: ChromeIconName; name: string; detail: string }> = [
  { icon: 'course', name: 'Дерево курса', detail: 'Разделы, модули и уроки' },
  { icon: 'practice', name: 'Задания', detail: 'Starter files и проверки' },
  { icon: 'projects', name: 'Проекты', detail: 'GitHub и ZIP snapshots' },
  { icon: 'profile', name: 'Пользователи', detail: 'Профили и прогресс' },
  { icon: 'comments', name: 'Комментарии', detail: 'Модерация обсуждений' },
]
</script>

<template>
  <div class="content-page">
    <PageTitlePlate
      eyebrow="ADMIN CONSOLE // PROTECTED"
      title="Управление платформой"
      description="Доступ подтверждается браузерным guard и независимой admin policy в API."
      :mascot-src="gopherAdmin"
      mascot-placement="admin"
      tone="carbon"
    >
      <template #aside><span class="admin-badge">ADMIN</span></template>
    </PageTitlePlate>

    <BevelPanel tone="light">
      <PanelHeader
        label="Модули управления"
        icon="admin"
        :meta="session.isSuccess.value ? 'Access verified' : 'Checking policy'"
      />
      <div class="admin-grid">
        <button v-for="section in sections" :key="section.name" type="button" disabled>
          <span class="admin-grid__icon"><ChromeIcon :name="section.icon" size="md" /></span>
          <strong>{{ section.name }}</strong>
          <small>{{ section.detail }}</small>
          <ForwardCue class="admin-grid__forward" surface="chip" size="sm" tone="muted" />
        </button>
      </div>
    </BevelPanel>

    <BevelPanel tone="inset">
      <PanelHeader label="Статус интеграций" icon="info" />
      <div class="integration-strip">
        <span v-for="integration in integrationStatuses" :key="integration.label">
          <StatusLight :tone="integration.tone" />
          {{ integration.label }} / {{ integration.state }}
        </span>
      </div>
    </BevelPanel>
  </div>
</template>
