<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'

import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

import {
  type Course,
  type LessonSummary,
  isCourseRevisionConflict,
  learningErrorMessage,
  useUpdateCourseTree,
} from './api'

type DraftLesson = LessonSummary & { uiKey: string }
type DraftModule = {
  id: string
  title: string
  uiKey: string
  lessons: DraftLesson[]
}
type DraftSection = {
  id: string
  title: string
  uiKey: string
  modules: DraftModule[]
}

const props = defineProps<{ course: Course }>()
const emit = defineEmits<{ selectLesson: [lessonId: string]; reload: [] }>()
const updateTree = useUpdateCourseTree()
const form = reactive({ title: '', sections: [] as DraftSection[] })
const baseRevision = ref(0)
const dirty = ref(false)
const feedback = ref('')
const operationError = ref('')
const revisionConflict = ref(false)
const reloadingLatest = ref(false)
let keySequence = 0

const moduleOptions = computed(() =>
  form.sections.flatMap((section) =>
    section.modules.map((module) => ({
      key: module.uiKey,
      label: `${section.title} / ${module.title}`,
    })),
  ),
)

watch(
  () => props.course,
  (course) => {
    if (!dirty.value || reloadingLatest.value) {
      applyCourse(course)
      reloadingLatest.value = false
    }
  },
  { immediate: true },
)

function nextKey(prefix: string) {
  keySequence += 1
  return `${prefix}-${keySequence}`
}

function applyCourse(course: Course) {
  form.title = course.title
  form.sections = course.sections.map((section) => ({
    id: section.id,
    title: section.title,
    uiKey: section.id || nextKey('section'),
    modules: section.modules.map((module) => ({
      id: module.id,
      title: module.title,
      uiKey: module.id || nextKey('module'),
      lessons: module.lessons.map((lesson) => ({
        ...lesson,
        uiKey: lesson.id || nextKey('lesson'),
      })),
    })),
  }))
  baseRevision.value = course.revision || 0
  dirty.value = false
  feedback.value = ''
  operationError.value = ''
  revisionConflict.value = false
}

function markDirty() {
  dirty.value = true
  feedback.value = ''
  operationError.value = ''
}

function moveItem<T>(items: T[], index: number, direction: -1 | 1) {
  const target = index + direction
  if (target < 0 || target >= items.length) return
  const [item] = items.splice(index, 1)
  if (!item) return
  items.splice(target, 0, item)
  markDirty()
}

function addSection() {
  form.sections.push({ id: '', title: 'Новый раздел', uiKey: nextKey('section'), modules: [] })
  markDirty()
}

function addModule(section: DraftSection) {
  section.modules.push({ id: '', title: 'Новый модуль', uiKey: nextKey('module'), lessons: [] })
  markDirty()
}

function addLesson(module: DraftModule) {
  const number = keySequence + 1
  module.lessons.push({
    id: '',
    slug: `new-lesson-${number}`,
    title: 'Новый урок',
    summary: '',
    position: module.lessons.length,
    uiKey: nextKey('lesson'),
  })
  markDirty()
}

function moveModule(moduleKey: string, targetSectionKey: string) {
  let moved: DraftModule | undefined
  for (const section of form.sections) {
    const index = section.modules.findIndex((module) => module.uiKey === moduleKey)
    if (index >= 0) [moved] = section.modules.splice(index, 1)
  }
  const target = form.sections.find((section) => section.uiKey === targetSectionKey)
  if (moved && target) {
    target.modules.push(moved)
    markDirty()
  }
}

function moveLesson(lessonKey: string, targetModuleKey: string) {
  let moved: DraftLesson | undefined
  for (const section of form.sections) {
    for (const module of section.modules) {
      const index = module.lessons.findIndex((lesson) => lesson.uiKey === lessonKey)
      if (index >= 0) [moved] = module.lessons.splice(index, 1)
    }
  }
  const target = form.sections
    .flatMap((section) => section.modules)
    .find((module) => module.uiKey === targetModuleKey)
  if (moved && target) {
    target.lessons.push(moved)
    markDirty()
  }
}

async function saveTree() {
  operationError.value = ''
  revisionConflict.value = false
  try {
    const updated = await updateTree.mutateAsync({
      expectedRevision: baseRevision.value,
      title: form.title,
      sections: form.sections.map((section) => ({
        id: section.id,
        title: section.title,
        modules: section.modules.map((module) => ({
          id: module.id,
          title: module.title,
          lessons: module.lessons.map(({ id, slug, title, summary }) => ({ id, slug, title, summary })),
        })),
      })),
    })
    applyCourse(updated)
    feedback.value = 'Дерево курса сохранено.'
  } catch (error) {
    operationError.value = learningErrorMessage(error, 'Не удалось сохранить дерево курса.')
    revisionConflict.value = isCourseRevisionConflict(error)
  }
}

function reloadLatest() {
  reloadingLatest.value = true
  emit('reload')
}

function eventValue(event: Event) {
  return (event.target as HTMLSelectElement).value
}
</script>

<template>
  <section class="admin-tree-editor" aria-label="Дерево курса">
    <PanelHeader label="Дерево курса" icon="course" :meta="`rev ${baseRevision}`" />
    <form @submit.prevent="saveTree">
      <fieldset class="admin-tree-editor__fields" :disabled="updateTree.isPending.value">
      <label class="admin-tree-editor__course">
        <span>Название курса</span>
        <input v-model="form.title" maxlength="160" required @input="markDirty()" />
      </label>

      <div class="admin-tree-sections">
        <article v-for="(section, sectionIndex) in form.sections" :key="section.uiKey" class="admin-tree-section">
          <header>
            <span>SECTION {{ String(sectionIndex + 1).padStart(2, '0') }}</span>
            <input v-model="section.title" aria-label="Название раздела" maxlength="160" required @input="markDirty()" />
            <button type="button" :disabled="sectionIndex === 0" @click="moveItem(form.sections, sectionIndex, -1)">ВЫШЕ</button>
            <button type="button" :disabled="sectionIndex === form.sections.length - 1" @click="moveItem(form.sections, sectionIndex, 1)">НИЖЕ</button>
          </header>

          <div class="admin-tree-modules">
            <article v-for="(module, moduleIndex) in section.modules" :key="module.uiKey" class="admin-tree-module">
              <header>
                <span>MODULE {{ String(moduleIndex + 1).padStart(2, '0') }}</span>
                <input v-model="module.title" aria-label="Название модуля" maxlength="160" required @input="markDirty()" />
                <button type="button" :disabled="moduleIndex === 0" @click="moveItem(section.modules, moduleIndex, -1)">ВЫШЕ</button>
                <button type="button" :disabled="moduleIndex === section.modules.length - 1" @click="moveItem(section.modules, moduleIndex, 1)">НИЖЕ</button>
                <label>
                  <span>Раздел</span>
                  <select :value="section.uiKey" @change="moveModule(module.uiKey, eventValue($event))">
                    <option v-for="target in form.sections" :key="target.uiKey" :value="target.uiKey">
                      {{ target.title }}
                    </option>
                  </select>
                </label>
              </header>

              <div class="admin-tree-lessons">
                <article v-for="(lesson, lessonIndex) in module.lessons" :key="lesson.uiKey" class="admin-tree-lesson">
                  <button
                    v-if="lesson.id"
                    type="button"
                    class="admin-tree-lesson__select"
                    @click="emit('selectLesson', lesson.id)"
                  >
                    {{ lesson.title }}
                  </button>
                  <input v-else v-model="lesson.title" aria-label="Название нового урока" maxlength="200" required @input="markDirty()" />
                  <label>
                    <span>Slug</span>
                    <input v-model="lesson.slug" :readonly="Boolean(lesson.id)" maxlength="120" required @input="markDirty()" />
                  </label>
                  <button type="button" :disabled="lessonIndex === 0" @click="moveItem(module.lessons, lessonIndex, -1)">ВЫШЕ</button>
                  <button type="button" :disabled="lessonIndex === module.lessons.length - 1" @click="moveItem(module.lessons, lessonIndex, 1)">НИЖЕ</button>
                  <label>
                    <span>Модуль</span>
                    <select :value="module.uiKey" @change="moveLesson(lesson.uiKey, eventValue($event))">
                      <option v-for="target in moduleOptions" :key="target.key" :value="target.key">
                        {{ target.label }}
                      </option>
                    </select>
                  </label>
                </article>
              </div>
              <button type="button" class="admin-tree-add" @click="addLesson(module)">+ УРОК</button>
            </article>
          </div>
          <button type="button" class="admin-tree-add" @click="addModule(section)">+ МОДУЛЬ</button>
        </article>
      </div>

      <button type="button" class="admin-tree-add" @click="addSection">+ РАЗДЕЛ</button>
      <div v-if="operationError" class="form-feedback form-feedback--error" role="alert">
        <p>{{ operationError }}</p>
        <SignalButton
          v-if="revisionConflict"
          label="Загрузить актуальное дерево"
          kind="utility"
          type="button"
          @click="reloadLatest"
        />
      </div>
      <p v-else-if="feedback" class="form-feedback" role="status">{{ feedback }}</p>
      <div class="admin-tree-editor__actions">
        <span>{{ dirty ? 'Есть несохранённые изменения дерева' : 'Дерево синхронизировано' }}</span>
        <SignalButton
          label="Сохранить дерево"
          type="submit"
          :disabled="!dirty || updateTree.isPending.value || revisionConflict"
        />
      </div>
      </fieldset>
    </form>
  </section>
</template>
