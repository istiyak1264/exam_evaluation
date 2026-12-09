import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { api, SESSION_KEY, tokens } from './api'
import { toast } from './components/toast'

const AuthContext = createContext(null)

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    if (!tokens.access && !tokens.session) { setLoading(false); return }
    api.me()
      .then((r) => setUser(r.user))
      // A rejected session is cleared by the API client; a network error keeps
      // the stored session so the next page load can resume it.
      .catch(() => {})
      .finally(() => setLoading(false))
  }, [])

  // The session ended without the user signing out (refresh token expired or
  // revoked): leave the protected pages and say why.
  useEffect(() => {
    const onCleared = (e) => {
      setUser((u) => {
        if (u && e.detail?.reason === 'expired') toast.fail('Your session has expired. Please sign in again.')
        return null
      })
    }
    // Signing in or out in another tab applies here too.
    const onStorage = (e) => {
      if (e.key !== SESSION_KEY && e.key !== null) return
      if (!e.newValue) { tokens.forget(); setUser(null) }
      else api.me().then((r) => setUser(r.user)).catch(() => {})
    }
    window.addEventListener('auth:cleared', onCleared)
    window.addEventListener('storage', onStorage)
    return () => {
      window.removeEventListener('auth:cleared', onCleared)
      window.removeEventListener('storage', onStorage)
    }
  }, [])

  const signIn = useCallback(async (email, password) => {
    const res = await api.login(email, password)
    tokens.set(res.access_token)
    setUser(res.user)
  }, [])

  const signOut = useCallback(async () => {
    try { await api.logout() } catch { /* best effort */ }
    tokens.clear()
    setUser(null)
  }, [])

  const value = useMemo(() => ({ user, loading, signIn, signOut }), [user, loading, signIn, signOut])
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth outside provider')
  return ctx
}
