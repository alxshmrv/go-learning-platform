import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'

import { APIError, useAPI } from '@/shared/api/client'

export type ProgressStatus = 'not_started' | 'in_progress' | 'completed'
export type ProgressAchievementCode =
  | 'first_task'
  | 'first_lesson'
  | 'three_day_streak'
  | 'active_hour'

export type ProgressAggregate = {
  status: ProgressStatus
  progressPercent: number
  completedLessons: number
  totalLessons: number
}

export type ProgressLesson = {
  id: string
  slug: string
  title: string
  summary: string
  position: number
  versionId: string
  versionNumber: number
  status: ProgressStatus
  completionAvailable: boolean
  completedLessonVersionId?: string
  completedVersionNumber?: number
  completedAt?: string
  requiredTasks: number
  completedTasks: number
}

export type ProgressModule = {
  id: string
  title: string
  position: number
  aggregate: ProgressAggregate
  lessons: ProgressLesson[]
}

export type ProgressSection = {
  id: string
  title: string
  position: number
  aggregate: ProgressAggregate
  modules: ProgressModule[]
}

export type ProgressOverview = {
  courseId: string
  courseSlug: string
  courseTitle: string
  aggregate: ProgressAggregate
  tasks: {
    required: number
    completed: number
    inProgress: number
    attempts: number
    completedIndependently: number
    completedAfterSolution: number
  }
  activity: {
    totalActiveSeconds: number
    lastActivityAt: string | null
    currentStreakDays: number
    longestStreakDays: number
    todayActive: boolean
    calendar: Array<{ date: string; activeSeconds: number }>
  }
  achievements: Array<{
    code: ProgressAchievementCode
    unlocked: boolean
    current: number
    target: number
  }>
  sections: ProgressSection[]
  recommended: { id: string; slug: string; title: string } | null
}

export const progressQueryKeys = {
  all: ['progress'] as const,
  overview: (timezoneOffsetMinutes: number) =>
    ['progress', 'overview', timezoneOffsetMinutes] as const,
}

export function browserTimezoneOffsetMinutes(date = new Date()) {
  return -date.getTimezoneOffset()
}

function progressOverviewPath(timezoneOffsetMinutes: number) {
  return `/api/v1/progress?timezoneOffsetMinutes=${timezoneOffsetMinutes}`
}

const progressErrorMessages: Record<string, string> = {
  progress_invalid: 'Не удалось определить пользователя или версию урока.',
  progress_not_found: 'Опубликованный урок не найден.',
  progress_version_conflict: 'Урок обновился. Перезагрузите страницу перед завершением.',
  lesson_completion_not_ready: 'Сначала завершите все обязательные задания урока.',
}

export function progressErrorMessage(error: unknown, fallback: string) {
  if (!(error instanceof APIError) || !error.code) return fallback
  return progressErrorMessages[error.code] || fallback
}

export function findProgressLesson(overview: ProgressOverview | undefined, lessonId: string) {
  for (const section of overview?.sections || []) {
    for (const module of section.modules) {
      const lesson = module.lessons.find((candidate) => candidate.id === lessonId)
      if (lesson) return lesson
    }
  }
  return undefined
}

export function useProgressOverview() {
  const api = useAPI()
  const timezoneOffsetMinutes = browserTimezoneOffsetMinutes()
  return useQuery({
    queryKey: progressQueryKeys.overview(timezoneOffsetMinutes),
    queryFn: ({ signal }) =>
      api.json<ProgressOverview>(progressOverviewPath(timezoneOffsetMinutes), { signal }),
  })
}

export function useCompleteLesson() {
  const api = useAPI()
  const queryClient = useQueryClient()
  const timezoneOffsetMinutes = browserTimezoneOffsetMinutes()
  return useMutation({
    mutationFn: ({ lessonId, lessonVersionId }: { lessonId: string; lessonVersionId: string }) =>
      api.json<ProgressOverview>(
        `/api/v1/progress/lessons/${encodeURIComponent(lessonId)}/complete?timezoneOffsetMinutes=${timezoneOffsetMinutes}`,
        {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ lessonVersionId }),
        },
      ),
    onSuccess: async (overview) => {
      await queryClient.cancelQueries({ queryKey: progressQueryKeys.overview(timezoneOffsetMinutes) })
      queryClient.setQueryData(progressQueryKeys.overview(timezoneOffsetMinutes), overview)
    },
  })
}

export function useRecordActivity() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({
      activeSeconds,
      timezoneOffsetMinutes,
    }: {
      activeSeconds: number
      timezoneOffsetMinutes: number
    }) =>
      api.json<ProgressOverview>('/api/v1/progress/activity/heartbeat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ activeSeconds, timezoneOffsetMinutes }),
      }),
    onSuccess: async (overview, variables) => {
      const queryKey = progressQueryKeys.overview(variables.timezoneOffsetMinutes)
      await queryClient.cancelQueries({ queryKey })
      queryClient.setQueryData(queryKey, overview)
    },
  })
}
