import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/vue-query'

import { APIError, useAPI } from '@/shared/api/client'

export type CommentTargetType = 'lesson' | 'task' | 'project'
export type CommentState = 'visible' | 'hidden' | 'deleted'

export type CommunityComment = {
  id: string
  targetType: CommentTargetType
  targetId: string
  parentCommentId?: string
  authorName: string
  body: string | null
  state: CommentState
  own: boolean
  createdAt: string
  replies?: CommunityComment[]
}

export type ModerationComment = Omit<CommunityComment, 'own' | 'replies'> & {
  authorSub: string
  authorRestricted: boolean
}

type CommentsPage = { comments: CommunityComment[]; nextCursor?: string }
type ModerationPage = { comments: ModerationComment[]; nextCursor?: string }

export const communityQueryKeys = {
  all: ['community'] as const,
  target: (targetType: CommentTargetType, targetId: string) =>
    ['community', 'target', targetType, targetId] as const,
  moderation: ['community', 'moderation'] as const,
}

const communityErrorMessages: Record<string, string> = {
  comment_invalid: 'Проверьте текст комментария и попробуйте ещё раз.',
  comment_not_found: 'Обсуждение или комментарий больше недоступны.',
  comment_forbidden: 'Удалить можно только свой комментарий.',
  comments_write_restricted: 'Администратор временно ограничил для вас новые комментарии.',
  comment_reply_unavailable: 'На этот комментарий больше нельзя ответить.',
}

export function communityErrorMessage(error: unknown, fallback: string) {
  if (!(error instanceof APIError) || !error.code) return fallback
  return communityErrorMessages[error.code] || fallback
}

function commentsPath(
  targetType: CommentTargetType,
  targetId: string,
  cursor: string,
) {
  const query = new URLSearchParams({ targetType, targetId })
  if (cursor) query.set('cursor', cursor)
  return `/api/v1/comments?${query}`
}

export function useComments(targetType: CommentTargetType, targetId: string) {
  const api = useAPI()
  return useInfiniteQuery({
    queryKey: communityQueryKeys.target(targetType, targetId),
    initialPageParam: '',
    queryFn: ({ pageParam, signal }) =>
      api.json<CommentsPage>(commentsPath(targetType, targetId, pageParam), { signal }),
    getNextPageParam: (page) => page.nextCursor || undefined,
  })
}

export function useCreateComment(targetType: CommentTargetType, targetId: string) {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ body, parentCommentId }: { body: string; parentCommentId?: string }) =>
      api.json<CommunityComment>('/api/v1/comments', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ targetType, targetId, body, parentCommentId }),
      }),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: communityQueryKeys.target(targetType, targetId) }),
  })
}

export function useDeleteComment(targetType: CommentTargetType, targetId: string) {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (commentId: string) =>
      api.blob(`/api/v1/comments/${encodeURIComponent(commentId)}`, { method: 'DELETE' }),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: communityQueryKeys.target(targetType, targetId) }),
  })
}

export function useModerationComments() {
  const api = useAPI()
  return useInfiniteQuery({
    queryKey: communityQueryKeys.moderation,
    initialPageParam: '',
    queryFn: ({ pageParam, signal }) => {
      const query = pageParam ? `?cursor=${encodeURIComponent(pageParam)}` : ''
      return api.json<ModerationPage>(`/api/v1/admin/comments${query}`, { signal })
    },
    getNextPageParam: (page) => page.nextCursor || undefined,
  })
}

export function useSetCommentVisibility() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ commentId, hidden }: { commentId: string; hidden: boolean }) =>
      api.blob(`/api/v1/admin/comments/${encodeURIComponent(commentId)}/visibility`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ hidden }),
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: communityQueryKeys.all }),
  })
}

export function useAdminDeleteComment() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (commentId: string) =>
      api.blob(`/api/v1/admin/comments/${encodeURIComponent(commentId)}`, { method: 'DELETE' }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: communityQueryKeys.all }),
  })
}

export function useSetCommentRestriction() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ userSub, restricted }: { userSub: string; restricted: boolean }) =>
      api.blob('/api/v1/admin/comment-restrictions', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ userSub, restricted }),
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: communityQueryKeys.all }),
  })
}
