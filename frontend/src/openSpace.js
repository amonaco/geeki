import { shallowRef } from 'vue'

// The space on screen, kept current by SpaceView for the path bar and sidebar,
// which sit outside it: { key, space, pages, error }.
export const openSpace = shallowRef(null)
