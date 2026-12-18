import { useAccess } from './useAccess'

export function useIsAdmin(): boolean {
  const { isFullScope, isDelegated } = useAccess()
  return isFullScope && !isDelegated
}
