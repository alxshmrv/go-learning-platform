import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, toValue, type MaybeRefOrGetter } from 'vue'

import { APIError, useAPI } from '@/shared/api/client'

export type LessonStatus = 'draft' | 'preview' | 'published'
export type LessonBlockKind = 'markdown' | 'code' | 'callout' | 'csharp_comparison'
export type CalloutTone = 'info' | 'warning' | 'important'

export type LessonBlock = {
  id: string
  position: number
  kind: LessonBlockKind
  title?: string
  body: string
  language?: string
  calloutTone?: CalloutTone
  renderedHtml?: string
}

export type LessonDocument = {
  lessonId: string
  slug: string
  versionId: string
  status: LessonStatus
  versionNumber?: number
  publishedVersionNumber?: number
  revision?: number
  title: string
  summary: string
  publishedAt?: string
  blocks: LessonBlock[]
}

export type LessonSummary = {
  id: string
  slug: string
  position: number
  title: string
  summary: string
  publishedVersionNumber?: number
  workingStatus?: LessonStatus
  workingRevision?: number
}

export type Course = {
  id: string
  slug: string
  title: string
  sections: Array<{
    id: string
    title: string
    position: number
    modules: Array<{
      id: string
      title: string
      position: number
      lessons: LessonSummary[]
    }>
  }>
}

export type LessonBlockInput = Omit<LessonBlock, 'id' | 'position' | 'renderedHtml'>

export type UpdateLessonDraftInput = {
  expectedRevision: number
  title: string
  summary: string
  blocks: LessonBlockInput[]
}

export type PublishLessonResult = {
  publishedLesson: LessonDocument
  workingDraft: LessonDocument
}

export const learningQueryKeys = {
  publishedCourse: ['learning', 'course', 'published'] as const,
  adminCourse: ['learning', 'course', 'admin'] as const,
  publishedLesson: (slug: string) => ['learning', 'lesson', 'published', slug] as const,
  draft: (lessonId: string) => ['learning', 'lesson', 'draft', lessonId] as const,
}

const learningErrorMessages: Record<string, string> = {
  lesson_revision_conflict:
    'Черновик уже изменён другим запросом. Загрузите актуальную версию.',
  lesson_state_conflict: 'Сначала откройте актуальный preview, затем повторите публикацию.',
  lesson_draft_invalid: 'Черновик не прошёл проверку. Проверьте поля и блоки.',
  lesson_not_found: 'Урок или его рабочая версия не найдены.',
}

export function learningErrorMessage(error: unknown, fallback: string) {
  if (!(error instanceof APIError) || !error.code) return fallback
  return learningErrorMessages[error.code] || fallback
}

export function isLessonRevisionConflict(error: unknown) {
  return error instanceof APIError && error.code === 'lesson_revision_conflict'
}

export function usePublishedCourse() {
  const api = useAPI()
  return useQuery({
    queryKey: learningQueryKeys.publishedCourse,
    queryFn: ({ signal }) => api.json<Course>('/api/v1/course', { signal }),
  })
}

export function usePublishedLesson(slug: MaybeRefOrGetter<string>) {
  const api = useAPI()
  return useQuery({
    queryKey: computed(() => learningQueryKeys.publishedLesson(toValue(slug))),
    queryFn: ({ signal }) =>
      api.json<LessonDocument>(`/api/v1/lessons/${encodeURIComponent(toValue(slug))}`, {
        signal,
      }),
    enabled: computed(() => toValue(slug).length > 0),
  })
}

export function useAdminCourse() {
  const api = useAPI()
  return useQuery({
    queryKey: learningQueryKeys.adminCourse,
    queryFn: ({ signal }) => api.json<Course>('/api/v1/admin/course', { signal }),
  })
}

export function useLessonDraft(lessonId: MaybeRefOrGetter<string>) {
  const api = useAPI()
  return useQuery({
    queryKey: computed(() => learningQueryKeys.draft(toValue(lessonId))),
    queryFn: ({ signal }) =>
      api.json<LessonDocument>(
        `/api/v1/admin/lessons/${encodeURIComponent(toValue(lessonId))}/draft`,
        { signal },
      ),
    enabled: computed(() => toValue(lessonId).length > 0),
  })
}

export function useUpdateLessonDraft(lessonId: MaybeRefOrGetter<string>) {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: UpdateLessonDraftInput) =>
      api.json<LessonDocument>(
        `/api/v1/admin/lessons/${encodeURIComponent(toValue(lessonId))}/draft`,
        {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(input),
        },
      ),
    onSuccess: (draft) => {
      queryClient.setQueryData(learningQueryKeys.draft(toValue(lessonId)), draft)
      void queryClient.invalidateQueries({ queryKey: learningQueryKeys.adminCourse })
    },
  })
}

export function usePreviewLesson(lessonId: MaybeRefOrGetter<string>) {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (expectedRevision: number) =>
      api.json<LessonDocument>(
        `/api/v1/admin/lessons/${encodeURIComponent(toValue(lessonId))}/preview`,
        {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ expectedRevision }),
        },
      ),
    onSuccess: (draft) => {
      queryClient.setQueryData(learningQueryKeys.draft(toValue(lessonId)), draft)
      void queryClient.invalidateQueries({ queryKey: learningQueryKeys.adminCourse })
    },
  })
}

export function usePublishLesson(lessonId: MaybeRefOrGetter<string>) {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (expectedRevision: number) =>
      api.json<PublishLessonResult>(
        `/api/v1/admin/lessons/${encodeURIComponent(toValue(lessonId))}/publish`,
        {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ expectedRevision }),
        },
      ),
    onSuccess: ({ publishedLesson, workingDraft }) => {
      queryClient.setQueryData(learningQueryKeys.draft(toValue(lessonId)), workingDraft)
      queryClient.setQueryData(learningQueryKeys.publishedLesson(publishedLesson.slug), publishedLesson)
      void queryClient.invalidateQueries({ queryKey: learningQueryKeys.publishedCourse })
      void queryClient.invalidateQueries({ queryKey: learningQueryKeys.adminCourse })
    },
  })
}
