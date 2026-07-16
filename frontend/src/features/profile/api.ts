import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'

import { useAPI } from '@/shared/api/client'

export type UserProfile = {
  subject: string
  displayName: string
  autoExpandCSharp: boolean
  hasAvatar: boolean
  avatarUrl?: string
}

const profileKey = ['profile'] as const

export function useProfile() {
  const api = useAPI()
  return useQuery({
    queryKey: profileKey,
    queryFn: ({ signal }) => api.json<UserProfile>('/api/v1/profile', { signal }),
  })
}

export function useProfileAvatar() {
  const api = useAPI()
  return {
    download: () => api.blob('/api/v1/profile/avatar'),
  }
}

export function useUpdateProfile() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: Pick<UserProfile, 'displayName' | 'autoExpandCSharp'>) =>
      api.json<UserProfile>('/api/v1/profile', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(input),
      }),
    onSuccess: (profile) => queryClient.setQueryData(profileKey, profile),
  })
}

export function useUploadAvatar() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (file: File) =>
      api.json<UserProfile>('/api/v1/profile/avatar', {
        method: 'PUT',
        headers: { 'Content-Type': file.type },
        body: file,
      }),
    onSuccess: (profile) => queryClient.setQueryData(profileKey, profile),
  })
}

export function useDeleteAvatar() {
  const api = useAPI()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => api.json<UserProfile>('/api/v1/profile/avatar', { method: 'DELETE' }),
    onSuccess: (profile) => queryClient.setQueryData(profileKey, profile),
  })
}
