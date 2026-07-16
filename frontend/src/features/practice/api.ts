import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, toValue, type MaybeRefOrGetter } from 'vue'

import { APIError, useAPI } from '@/shared/api/client'
import { progressQueryKeys } from '@/features/progress/api'

export type PracticeRunStatus =
  | 'accepted'
  | 'wrong_answer'
  | 'time_limit'
  | 'compile_error'
  | 'runtime_error'
  | 'internal_error'

export type PracticeRunInput = {
  source: string
  stdin: string
  signal?: AbortSignal
}

export type PracticeRunResult = {
  status: PracticeRunStatus
  description: string
  stdout: string
  stderr: string
  compileOutput: string
  message: string
  time: string
}

export type PracticeTaskKind = 'stdout' | 'go_test'
export type PracticeTaskStatus = 'not_started' | 'in_progress' | 'completed'
export type PracticeOperation = 'run' | 'test'

export type PracticeFile = {
  path: string
  content: string
}

export type PracticeResult = PracticeRunResult & {
  operation: PracticeOperation
  passed: boolean
}

export type PracticeTaskState = {
  status: PracticeTaskStatus
  attempts: number
  solutionViewed: boolean
  completed: boolean
  firstSucceededAt?: string
  lastSucceededAt?: string
  lastResult?: PracticeResult
}

export type PracticeTask = {
  id: string
  versionId: string
  versionNumber: number
  kind: PracticeTaskKind
  title: string
  instructions: string
  files: PracticeFile[]
  state: PracticeTaskState
}

type PracticeFilesInput = {
  versionId: string
  files: PracticeFile[]
}

type PracticeRunTaskInput = PracticeFilesInput & { stdin: string }

export type PracticeExecution = {
  result: PracticeResult
  state: PracticeTaskState
}

export type PracticeFormat = {
  files: PracticeFile[]
  state: PracticeTaskState
}

export type PracticeSolution = {
  versionId: string
  files: PracticeFile[]
  state: PracticeTaskState
}

export const practiceQueryKeys = {
  task: (taskId: string) => ['practice', 'task', taskId] as const,
}

const practiceErrorMessages: Record<string, string> = {
  practice_run_invalid: 'Программа не укладывается в ограничения технической проверки.',
  practice_rate_limited: 'Слишком много запусков. Подождите немного и повторите.',
  runner_unavailable: 'Сервис запуска кода временно недоступен. Повторите позже.',
  practice_invalid: 'Файлы не соответствуют опубликованной версии задания.',
  practice_version_conflict: 'Задание обновилось. Перезагрузите страницу и продолжите с новой версией.',
  practice_not_found: 'Задание не найдено в актуальной версии урока.',
}

export function practiceRunErrorMessage(error: unknown) {
  if (error instanceof APIError && error.code) {
    return practiceErrorMessages[error.code] || 'Не удалось выполнить программу.'
  }
  return 'Не удалось выполнить программу.'
}

export function useRunPracticeSpike() {
  const api = useAPI()
  return useMutation({
    mutationFn: ({ source, stdin, signal }: PracticeRunInput) =>
      api.json<PracticeRunResult>('/api/v1/practice/spike/run', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ source, stdin }),
        signal,
      }),
  })
}

export function usePracticeTask(taskId: MaybeRefOrGetter<string>) {
  const api = useAPI()
  return useQuery({
    queryKey: computed(() => practiceQueryKeys.task(toValue(taskId))),
    queryFn: ({ signal }) =>
      api.json<PracticeTask>(`/api/v1/practice/tasks/${encodeURIComponent(toValue(taskId))}`, {
        signal,
      }),
    enabled: computed(() => toValue(taskId).length > 0),
  })
}

function usePracticeMutation<TInput extends PracticeFilesInput, TResult>(
  taskId: MaybeRefOrGetter<string>,
  operation: 'draft' | 'run' | 'test' | 'format',
  method: 'PUT' | 'POST',
) {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: TInput) =>
      api.json<TResult>(
        `/api/v1/practice/tasks/${encodeURIComponent(toValue(taskId))}/${operation}`,
        {
          method,
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(input),
        },
      ),
    onSuccess: (result) => {
      const state = (result as { state?: PracticeTaskState }).state
      if (!state) return
      queryClient.setQueryData<PracticeTask>(practiceQueryKeys.task(toValue(taskId)), (current) =>
        current ? { ...current, state } : current,
      )
      if (operation !== 'draft') {
        void queryClient.invalidateQueries({ queryKey: progressQueryKeys.all })
      }
    },
  })
}

export function useSavePracticeDraft(taskId: MaybeRefOrGetter<string>) {
  return usePracticeMutation<PracticeFilesInput, { state: PracticeTaskState }>(taskId, 'draft', 'PUT')
}

export function useRunPracticeTask(taskId: MaybeRefOrGetter<string>) {
  return usePracticeMutation<PracticeRunTaskInput, PracticeExecution>(taskId, 'run', 'POST')
}

export function useTestPracticeTask(taskId: MaybeRefOrGetter<string>) {
  return usePracticeMutation<PracticeFilesInput, PracticeExecution>(taskId, 'test', 'POST')
}

export function useFormatPracticeTask(taskId: MaybeRefOrGetter<string>) {
  return usePracticeMutation<PracticeFilesInput, PracticeFormat>(taskId, 'format', 'POST')
}

export function useViewPracticeSolution(taskId: MaybeRefOrGetter<string>) {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (versionId: string) =>
      api.json<PracticeSolution>(
        `/api/v1/practice/tasks/${encodeURIComponent(toValue(taskId))}/solution`,
        {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ versionId }),
        },
      ),
    onSuccess: (result) => {
      queryClient.setQueryData<PracticeTask>(practiceQueryKeys.task(toValue(taskId)), (current) =>
        current ? { ...current, state: result.state } : current,
      )
      void queryClient.invalidateQueries({ queryKey: progressQueryKeys.all })
    },
  })
}
