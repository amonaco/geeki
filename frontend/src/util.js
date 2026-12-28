import { ref } from 'vue'

export const ROLES = {
  viewer: 'Can view',
  editor: 'Can edit',
  admin: 'Space admin',
}

export const ORG_ROLES = {
  member: 'Member',
  admin: 'Organization admin',
}

export const canEdit = (space) => space.role === 'editor' || space.role === 'admin'

// Where the API manages a space.
export const spaceApi = ({ key, organization }) => (organization ? `/organizations/${organization.key}` : '') + `/spaces/${key}`

export const formatDate = (unix) =>
  new Date(unix * 1000).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })

// Tracks the busy and error state of an async action.
export function useAction(fn) {
  const busy = ref(false)
  const error = ref('')
  async function run(...args) {
    if (busy.value) return
    busy.value = true
    error.value = ''
    try {
      return await fn(...args)
    } catch (e) {
      error.value = e.message
    } finally {
      busy.value = false
    }
  }
  return { busy, error, run }
}

// The names in the address bar after the first one.
export const pageNames = (route) => [route.params.path ?? []].flat().filter(Boolean)

// The path in the address bar, whatever it leads to.
export const nodePath = (route) => ['', route.params.key, ...pageNames(route)].join('/')

// A page's parent is the rest of its path, down to the space itself.
export const parentPath = (path) => path.slice(0, path.lastIndexOf('/'))

export const within = (path, top) => path === top || path.startsWith(top + '/')

// The pages from the top of the space down to path, itself included.
export const pageTrail = (pages, path) =>
  pages.filter((p) => within(path, p.path)).sort((a, b) => a.path.length - b.path.length)

// Flattens [{id, parentId, title}] into depth-first order with a depth on each.
export function flattenTree(pages, excludePath = null) {
  const children = new Map()
  for (const p of pages) {
    if (!children.has(p.parentId)) children.set(p.parentId, [])
    children.get(p.parentId).push(p)
  }
  const out = []
  const walk = (parentId, depth) => {
    for (const p of children.get(parentId) || []) {
      if (p.path === excludePath) continue // skips its descendants too
      out.push({ ...p, depth, hasChildren: children.has(p.id) })
      walk(p.id, depth + 1)
    }
  }
  walk(null, 0)
  return out
}
