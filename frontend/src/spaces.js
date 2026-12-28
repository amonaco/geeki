import { ref } from 'vue'
import { api, node } from './api'

// What the root of the tree lists, shared by the sidebar and the welcome page.
// Personal spaces are kept apart: people reach their own through "My space".
export const spaces = ref(null)
export const spacesError = ref('')

export async function loadSpaces() {
  try {
    const root = await api.get(node('/'))
    spaces.value = root.children.map((c) => c.space).filter((s) => !s.owner)
    spacesError.value = ''
  } catch (e) {
    spacesError.value = e.message
  }
}
