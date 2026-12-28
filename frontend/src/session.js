import { reactive } from 'vue'
import { api } from './api'

export const session = reactive({ user: null, loaded: false })

// Whether a space is the user's own ("My space").
export const isMine = (space) => !!space.owner && space.owner.id === session.user?.id

// Restores the session from the cookie, once, on the first navigation.
export async function loadSession() {
  if (session.loaded) return
  try {
    session.user = await api.get('/me')
  } catch (e) {
    if (e.status !== 401) throw e
  }
  session.loaded = true
}

export async function signIn(path, body) {
  session.user = await api.post(path, body)
  session.loaded = true
}

export async function signOut() {
  await api.post('/auth/logout')
  session.user = null
}
