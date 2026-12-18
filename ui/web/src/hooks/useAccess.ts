import { useQuery } from '@tanstack/react-query'
import { getAuthMe } from '../api/client'
import type { AccessExplanation, AuthMeResponse } from '../api/types'
import { useSessionStore } from '../store/session'

export interface AccessState {
  me: AuthMeResponse | undefined
  isLoading: boolean
  isFullScope: boolean
  isDelegated: boolean
  explain: AccessExplanation | undefined
  can: (capability: string) => boolean
}

export function useAccess(): AccessState {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const query = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
    staleTime: 30_000,
    retry: false,
  })
  const me = query.data
  const capSet = new Set(me?.capabilities ?? [])
  const isFullScope = Boolean(me?.scope_all && !me?.delegated)
  const isDelegated = Boolean(me?.delegated)

  return {
    me,
    isLoading: query.isLoading,
    isFullScope,
    isDelegated,
    explain: me?.access_explain,
    can: (capability: string) => {
      if (!me) return false
      if (capSet.has(capability)) return true
      return isFullScope
    },
  }
}

export function useCan(capability: string): boolean {
  return useAccess().can(capability)
}
