import { computed, shallowRef } from 'vue'
import { nodePath, within } from './util'

// What is on screen, for the path bar and sidebar, which sit outside it. base is
// the address it was loaded from, which tells whether it is still current.

// The first step of the path, kept by NodeView: { base, org, spaces, error }.
// org is null when it is a space.
export const openTop = shallowRef(null)
// The space, kept by SpaceView: { base, space, pages, error }.
export const openSpace = shallowRef(null)

// The same, but only what the address is about.
export function useOpen(route) {
  const path = computed(() => (route.params.key ? nodePath(route) : ''))
  const current = (r) => computed(() => (r.value && within(path.value, r.value.base) ? r.value : null))
  const top = current(openTop)
  const atOrg = computed(() => !!top.value?.org && path.value === top.value.base)
  return { path, top, open: current(openSpace), atOrg }
}
