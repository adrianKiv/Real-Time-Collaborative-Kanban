import axios from 'axios'

const TOKEN_KEY = 'kanban.token'
const REFRESH_KEY = 'kanban.refresh'

// Access token is short-lived (30 min by default); the refresh token keeps the
// session alive across reloads. Both live in localStorage so a page refresh
// does not log the user out.
export const tokenStore = {
  get() {
    return localStorage.getItem(TOKEN_KEY)
  },
  set(token) {
    localStorage.setItem(TOKEN_KEY, token)
  },
  getRefresh() {
    return localStorage.getItem(REFRESH_KEY)
  },
  setRefresh(token) {
    if (token) localStorage.setItem(REFRESH_KEY, token)
  },
  clear() {
    localStorage.removeItem(TOKEN_KEY)
    localStorage.removeItem(REFRESH_KEY)
  },
}

const baseURL = import.meta.env.VITE_API_URL ?? 'http://localhost:8080/api'

const api = axios.create({
  baseURL,
  headers: { 'Content-Type': 'application/json' },
})

// Every request carries the bearer token when one is stored.
api.interceptors.request.use((config) => {
  const token = tokenStore.get()
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

// One refresh at a time: ten parallel 401s must not rotate the token ten times
// (the server revokes the old token, so the losers would be logged out).
let refreshInFlight = null

function refreshSession() {
  const refreshToken = tokenStore.getRefresh()
  if (!refreshToken) return Promise.resolve(null)

  if (!refreshInFlight) {
    refreshInFlight = axios
      .post(`${baseURL}/auth/refresh`, { refresh_token: refreshToken })
      .then(({ data }) => {
        const session = data.data
        tokenStore.set(session.token)
        tokenStore.setRefresh(session.refresh_token)
        return session.token
      })
      .finally(() => {
        refreshInFlight = null
      })
  }

  return refreshInFlight
}

function endSession() {
  tokenStore.clear()
  window.dispatchEvent(new Event('kanban:unauthorized'))
}

const AUTH_ENDPOINTS = /\/auth\/(login|register|refresh)$/

api.interceptors.response.use(
  (response) => response,
  async (error) => {
    const status = error.response?.status
    const config = error.config ?? {}
    const isAuthCall = AUTH_ENDPOINTS.test(config.url ?? '')

    if (status !== 401) return Promise.reject(error)

    // Wrong password or a failed refresh: the session is over.
    if (isAuthCall || config.__retried || !tokenStore.getRefresh()) {
      if (isAuthCall && /\/auth\/(login|register)$/.test(config.url ?? '')) {
        return Promise.reject(error)
      }
      endSession()
      return Promise.reject(error)
    }

    try {
      const token = await refreshSession()
      if (!token) {
        endSession()
        return Promise.reject(error)
      }
      config.__retried = true
      config.headers = { ...config.headers, Authorization: `Bearer ${token}` }
      return api.request(config)
    } catch (refreshError) {
      endSession()
      return Promise.reject(refreshError)
    }
  },
)

// API errors are `{ "error": "message" }`; surface that, never a raw axios string.
export function errorMessage(error, fallback = 'Something went wrong') {
  return error?.response?.data?.error ?? error?.response?.data?.details ?? fallback
}

export default api
