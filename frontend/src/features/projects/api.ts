import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, toValue, type MaybeRefOrGetter } from 'vue'

import { APIError, useAPI } from '@/shared/api/client'

export type ProjectDifficulty = 'beginner' | 'intermediate' | 'advanced'
export type ProjectSourceKind = 'github' | 'zip'
export type ProjectAnnotationKind = 'project' | 'file' | 'line'

export type ProjectMetadataInput = {
  title: string
  description: string
  difficulty: ProjectDifficulty
  topics: string[]
  technologies: string[]
  practices: string[]
}

export type ProjectRecord = ProjectMetadataInput & {
  id: string
  sourceKind: ProjectSourceKind
  sourceUrl?: string
  currentSnapshotId: string
  createdAt: string
}

export type ProjectSnapshot = {
  id: string
  ordinal: number
  commitSha?: string
  createdAt: string
}

export type ProjectFile = {
  path: string
  size: number
  sha256: string
  language: string
  lineCount: number
  viewable: boolean
  readme: boolean
}

export type ProjectAnnotation = {
  id: string
  kind: ProjectAnnotationKind
  snapshotId?: string
  path?: string
  lineStart?: number
  lineEnd?: number
  body: string
  createdAt: string
}

export type ProjectSummary = {
  project: ProjectRecord
  snapshot: ProjectSnapshot
}

export type ProjectDetail = ProjectSummary & {
  snapshots: ProjectSnapshot[]
  files: ProjectFile[]
  annotations: ProjectAnnotation[]
  readmeHtml: string
}

export type ProjectViewedFile = {
  path: string
  language: string
  content: string
  lineCount: number
}

export type ProjectFilters = {
  query: string
  difficulty: ProjectDifficulty | ''
  topic: string
  technology: string
  practice: string
}

type ProjectPage = { projects: ProjectSummary[]; nextCursor?: string }

export const projectQueryKeys = {
  all: ['projects'] as const,
  catalog: (filters: ProjectFilters) => ['projects', 'catalog', filters] as const,
  detail: (projectId: string, snapshotId: string) =>
    ['projects', 'detail', projectId, snapshotId || 'current'] as const,
  file: (projectId: string, snapshotId: string, path: string) =>
    ['projects', 'file', projectId, snapshotId, path] as const,
}

const projectErrorMessages: Record<string, string> = {
  project_invalid: 'Проверьте metadata, source и выбранные фильтры.',
  project_archive_rejected: 'Архив нарушает лимиты или содержит небезопасные пути.',
  project_not_found: 'Проект, снимок или файл больше недоступен.',
  project_conflict: 'Для этого source операция недоступна.',
  project_file_not_viewable: 'Файл бинарный или слишком большой для просмотра как text.',
  project_source_unavailable: 'Источник проекта или сохранённый snapshot сейчас недоступен.',
}

export function projectErrorMessage(error: unknown, fallback: string) {
  if (!(error instanceof APIError) || !error.code) return fallback
  return projectErrorMessages[error.code] || fallback
}

export function useProjectCatalog(filters: MaybeRefOrGetter<ProjectFilters>) {
  const api = useAPI()
  const normalized = computed(() => ({ ...toValue(filters) }))
  return useInfiniteQuery({
    queryKey: computed(() => projectQueryKeys.catalog(normalized.value)),
    initialPageParam: '',
    queryFn: ({ pageParam, signal }) =>
      api.json<ProjectPage>(projectCatalogPath(normalized.value, pageParam), { signal }),
    getNextPageParam: (page) => page.nextCursor || undefined,
  })
}

export function useProject(projectId: MaybeRefOrGetter<string>, snapshotId: MaybeRefOrGetter<string>) {
  const api = useAPI()
  return useQuery({
    queryKey: computed(() => projectQueryKeys.detail(toValue(projectId), toValue(snapshotId))),
    queryFn: ({ signal }) =>
      api.json<ProjectDetail>(projectDetailPath(toValue(projectId), toValue(snapshotId)), { signal }),
    enabled: computed(() => Boolean(toValue(projectId))),
  })
}

export function useProjectFile(
  projectId: MaybeRefOrGetter<string>,
  snapshotId: MaybeRefOrGetter<string>,
  path: MaybeRefOrGetter<string>,
  enabled: MaybeRefOrGetter<boolean>,
) {
  const api = useAPI()
  return useQuery({
    queryKey: computed(() =>
      projectQueryKeys.file(toValue(projectId), toValue(snapshotId), toValue(path)),
    ),
    queryFn: ({ signal }) =>
      api.json<ProjectViewedFile>(projectFilePath(
        toValue(projectId),
        toValue(snapshotId),
        toValue(path),
      ), { signal }),
    enabled: computed(() =>
      Boolean(toValue(enabled) && toValue(projectId) && toValue(snapshotId) && toValue(path)),
    ),
  })
}

export function useImportGitHubProject() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: ProjectMetadataInput & { sourceUrl: string }) =>
      api.json<ProjectDetail>('/api/v1/admin/projects/import/github', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(input),
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: projectQueryKeys.all }),
  })
}

export function useImportZIPProject() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ metadata, archive }: { metadata: ProjectMetadataInput; archive: File }) => {
      const form = new FormData()
      form.set('title', metadata.title)
      form.set('description', metadata.description)
      form.set('difficulty', metadata.difficulty)
      form.set('topics', JSON.stringify(metadata.topics))
      form.set('technologies', JSON.stringify(metadata.technologies))
      form.set('practices', JSON.stringify(metadata.practices))
      form.set('archive', archive)
      return api.json<ProjectDetail>('/api/v1/admin/projects/import/zip', {
        method: 'POST',
        body: form,
      })
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: projectQueryKeys.all }),
  })
}

export function useRefreshProject() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (projectId: string) =>
      api.json<ProjectDetail>(`/api/v1/admin/projects/${encodeURIComponent(projectId)}/refresh`, {
        method: 'POST',
      }),
    onSuccess: (detail) => {
      queryClient.setQueryData(
        projectQueryKeys.detail(detail.project.id, ''),
        detail,
      )
      return queryClient.invalidateQueries({ queryKey: projectQueryKeys.all })
    },
  })
}

export function useCreateProjectAnnotation() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({
      projectId,
      input,
    }: {
      projectId: string
      input: Omit<ProjectAnnotation, 'id' | 'createdAt'>
    }) =>
      api.json<ProjectAnnotation>(`/api/v1/admin/projects/${encodeURIComponent(projectId)}/annotations`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(input),
      }),
    onSuccess: (_annotation, variables) =>
      queryClient.invalidateQueries({
        queryKey: ['projects', 'detail', variables.projectId],
      }),
  })
}

export function useDeleteProjectAnnotation() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ projectId, annotationId }: { projectId: string; annotationId: string }) =>
      api.blob(
        `/api/v1/admin/projects/${encodeURIComponent(projectId)}/annotations/${encodeURIComponent(annotationId)}`,
        { method: 'DELETE' },
      ),
    onSuccess: (_result, variables) =>
      queryClient.invalidateQueries({
        queryKey: ['projects', 'detail', variables.projectId],
      }),
  })
}

export function splitProjectTags(value: string) {
  return [...new Set(
    value
      .split(',')
      .map((entry) => entry.trim())
      .filter(Boolean),
  )]
}

function projectCatalogPath(filters: ProjectFilters, cursor: string) {
  const query = new URLSearchParams()
  if (filters.query.trim()) query.set('query', filters.query.trim())
  if (filters.difficulty) query.set('difficulty', filters.difficulty)
  if (filters.topic.trim()) query.set('topic', filters.topic.trim())
  if (filters.technology.trim()) query.set('technology', filters.technology.trim())
  if (filters.practice.trim()) query.set('practice', filters.practice.trim())
  if (cursor) query.set('cursor', cursor)
  const encoded = query.toString()
  return encoded ? `/api/v1/projects?${encoded}` : '/api/v1/projects'
}

function projectDetailPath(projectId: string, snapshotId: string) {
  const project = encodeURIComponent(projectId)
  return snapshotId
    ? `/api/v1/projects/${project}/snapshots/${encodeURIComponent(snapshotId)}`
    : `/api/v1/projects/${project}`
}

function projectFilePath(projectId: string, snapshotId: string, path: string) {
  const query = new URLSearchParams({ path })
  return `/api/v1/projects/${encodeURIComponent(projectId)}/snapshots/${encodeURIComponent(snapshotId)}/file?${query}`
}
