import { computed, ref } from 'vue'
import { api, node } from './api'

// What the root of the tree lists, shared by the sidebar and the welcome page:
// organizations, and spaces with those inside organizations included. Personal
// spaces are kept apart: people reach their own through "My space".
export const orgs = ref(null)
export const spaces = ref(null)
export const spacesError = ref('')

export const spacesIn = (org) => spaces.value.filter((s) => s.organization?.key === org.key)
export const rootSpaces = computed(() => spaces.value?.filter((s) => !s.organization))

export async function loadSpaces() {
  try {
    const { children } = await api.get(node('/', '?recursive'))
    orgs.value = children.filter((c) => c.type === 'organization').map((c) => c.organization)
    spaces.value = children.filter((c) => c.type === 'space' && !c.space.owner).map((c) => c.space)
    spacesError.value = ''
  } catch (e) {
    spacesError.value = e.message
  }
}

export function forgetSpaces() {
  orgs.value = spaces.value = null
}
