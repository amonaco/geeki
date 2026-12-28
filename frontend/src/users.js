import { ref } from 'vue'
import { api } from './api'

// Every account, for site administrators; shared by the Users screen and its
// sidebar so that the counts always match the list.
export const users = ref(null)
// Passwords made by the last CSV upload. The API gives them only once, so they
// are kept until the administrator says they are done.
export const newPasswords = ref([])

export async function loadUsers() {
  users.value = await api.get('/admin/users')
}

export function forgetUsers() {
  users.value = null
  newPasswords.value = []
}
