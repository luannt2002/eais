import { useQuery } from '@tanstack/react-query'
import { getAuthMe } from '../api/client'
import { useSessionStore } from '../store/session'

export function useIsAdmin(): boolean {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const me = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
  })
  return Boolean(me.data?.scope_all || me.data?.roles.includes('admin'))
}
