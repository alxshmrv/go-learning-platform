import { useQuery } from '@tanstack/vue-query'

import { useAPI } from '@/shared/api/client'

export type AdminSession = {
  subject: string
  roles: string[]
}

export type PlatformReadiness = {
  status: string
}

const adminQueryKeys = {
  session: ['admin-session'] as const,
  readiness: ['platform-readiness'] as const,
}

export function useAdminSession() {
  const api = useAPI()
  return useQuery({
    queryKey: adminQueryKeys.session,
    queryFn: () => api.json<AdminSession>('/api/v1/admin/session'),
  })
}

export function usePlatformReadiness() {
  const api = useAPI()
  return useQuery({
    queryKey: adminQueryKeys.readiness,
    queryFn: () => api.json<PlatformReadiness>('/health/ready'),
    retry: false,
  })
}
