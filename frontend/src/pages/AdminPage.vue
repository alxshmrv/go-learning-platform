<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'

import gopherAdmin from '@/assets/brand/gopher-admin.png'
import { routeLocation, type PlatformRoute } from '@/app/navigation'
import { useAdminSession, usePlatformReadiness } from '@/features/admin/api'
import AdminLessonEditor from '@/features/learning/AdminLessonEditor.vue'
import AdminCourseTreeEditor from '@/features/learning/AdminCourseTreeEditor.vue'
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

const lessons = computed(() =>
  course.data.value?.sections.flatMap((section) =>
    section.modules.flatMap((module) => module.lessons),
  ) || [],
)
const selectedLessonId = ref('')
const selectedLesson = computed(() =>
  lessons.value.find((lesson) => lesson.id === selectedLessonId.value),
)
watch(
  lessons,
  (available) => {
    if (!available.some((lesson) => lesson.id === selectedLessonId.value)) {
      selectedLessonId.value = available[0]?.id || ''
    }
  },
  { immediate: true },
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
  {
    label: 'JUDGE0 RUNNER',
    state: readiness.isSuccess.value ? 'READY' : readiness.isError.value ? 'UNAVAILABLE' : 'CHECKING',
    tone: readiness.isSuccess.value ? 'ready' : readiness.isError.value ? 'error' : 'idle',
  },
])

const sections: Array<{ icon: ChromeIconName; name: string; detail: string; route?: PlatformRoute }> = [
  { icon: 'course', name: 'Дерево курса', detail: 'Разделы, модули и уроки' },
  { icon: 'practice', name: 'Задания', detail: 'Starter files и проверки' },
  { icon: 'projects', name: 'Проекты', detail: 'GitHub и ZIP snapshots', route: 'adminProjects' },
  { icon: 'profile', name: 'Пользователи', detail: 'Профили и прогресс' },
  { icon: 'comments', name: 'Комментарии', detail: 'Модерация обсуждений', route: 'adminComments' },
]
</script>

<template>
  <div class="content-page">
    <PageTitlePlate
      eyebrow="ADMIN CONSOLE // PROTECTED"
      title="Управление платформой"
      description="Дерево курса, типизированные блоки, preview и immutable publication."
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
        <template v-for="section in sections" :key="section.name">
          <RouterLink v-if="section.route" :to="routeLocation(section.route)">
            <span class="admin-grid__icon"><ChromeIcon :name="section.icon" size="md" /></span>
            <strong>{{ section.name }}</strong>
            <small>{{ section.detail }}</small>
            <ForwardCue class="admin-grid__forward" surface="chip" size="sm" />
          </RouterLink>
          <button v-else type="button" disabled>
            <span class="admin-grid__icon"><ChromeIcon :name="section.icon" size="md" /></span>
            <strong>{{ section.name }}</strong>
            <small>{{ section.detail }}</small>
            <ForwardCue class="admin-grid__forward" surface="chip" size="sm" tone="muted" />
          </button>
        </template>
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
    <section v-else class="admin-content-flow" aria-label="Управление контентом">
      <div class="admin-content-flow__path">
        <span>CONTENT PLATFORM</span>
        <strong>{{ course.data.value?.title }}</strong>
        <small>tree rev {{ course.data.value?.revision || 0 }} // {{ lessons.length }} lessons</small>
      </div>
      <BevelPanel tone="light">
        <AdminCourseTreeEditor
          v-if="course.data.value"
          :course="course.data.value"
          @select-lesson="selectedLessonId = $event"
          @reload="course.refetch()"
        />
      </BevelPanel>
      <AdminLessonEditor v-if="selectedLesson" :lesson-id="selectedLesson.id" />
      <BevelPanel v-else tone="light">
        <PanelHeader label="Выберите или создайте урок" icon="info" />
        <div class="content-state" role="status">
          В content spine пока нет рабочей копии урока.
        </div>
      </BevelPanel>
    </section>
  </div>
</template>
