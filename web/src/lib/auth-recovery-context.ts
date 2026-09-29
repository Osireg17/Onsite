import { createContext, useContext } from 'react'

export const AuthRecoveryContext = createContext<(() => void) | null>(null)

export function useAuthRecovery(): (() => void) | null {
  return useContext(AuthRecoveryContext)
}
