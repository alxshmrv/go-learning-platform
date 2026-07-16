<script setup lang="ts">
import { computed } from 'vue'

import gopherAdmin from '@/assets/brand/gopher-admin.png'
import { useAdminSession, usePlatformReadiness } from '@/features/admin/api'
import AdminLessonEditor from '@/features/learning/AdminLessonEditor.vue'
import { learningErrorMessage, useAdminCourse } from '@/features/learning/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import ChromeIcon from '@/shared/ui/ChromeIcon.vue'
import type { ChromeIconName } from '@/shared/ui/chrome-icons'
import ForwardCue from '@/shared/ui/ForwardCue.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'
import StatusLight from '@/shared/ui/StatusLight.vue'

const session = useAdminSession()
const readiness = usePlatformReadiness()
const course = useAdminCourse()

const firstLesson = computed(() =>
  course.data.value?.sections.flatMap((section) =>
    section.modules.flatMap((module) => module.lessons),
  )[0],
)
const courseError = computed(() =>
  learningErrorMessage(course.error.value, 'Не удалось загрузить content spine.'),
)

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
      description="Минимальный content flow: рабочая копия, preview и immutable publication."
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

    <div v-if="course.isPending.value" class="content-state" role="status">
      Загружаем дерево курса…
    </div>
    <BevelPanel v-else-if="course.isError.value" tone="light">
      <PanelHeader label="Content spine недоступен" icon="info" />
      <div class="content-state content-state--error" role="alert">
        <p>{{ courseError }}</p>
        <SignalButton label="Повторить" kind="utility" @click="course.refetch()" />
      </div>
    </BevelPanel>
    <section v-else-if="firstLesson" class="admin-content-flow" aria-label="Публикация урока">
      <div class="admin-content-flow__path">
        <span>CONTENT SPINE</span>
        <strong>{{ course.data.value?.title }}</strong>
        <small>{{ firstLesson.title }} // published v{{ firstLesson.publishedVersionNumber || 0 }}</small>
      </div>
      <AdminLessonEditor :lesson-id="firstLesson.id" />
    </section>
		<BevelPanel v-else tone="light">
			<PanelHeader label="Урок для редактирования не найден" icon="info" />
			<div class="content-state" role="status">
				В content spine пока нет рабочей копии урока.
			</div>
		</BevelPanel>
  </div>
</template>
