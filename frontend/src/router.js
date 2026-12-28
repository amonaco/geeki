import { createRouter, createWebHistory } from 'vue-router'
import { session, loadSession } from './session'
import { api, setUnauthorizedHandler } from './api'

// meta.path: the steps a screen adds to the path bar, after the space and page.
const step = (label) => () => [{ label }]
const ACTIONS = { edit: 'Edit', new: 'New page', history: 'History', comments: 'Comments', settings: 'Space settings' }
const ORG_ACTIONS = { new: 'New space', settings: 'Organization settings' }
function actionSteps({ path, query }, atOrg) {
  if (atOrg) return ORG_ACTIONS[query.action] ? [{ label: ORG_ACTIONS[query.action] }] : []
  if (query.version) return [{ label: 'History', to: { path, query: { action: 'history' } } }, { label: `Version ${query.version}` }]
  return ACTIONS[query.action] ? [{ label: ACTIONS[query.action] }] : []
}

const routes = [
  { path: '/login', component: () => import('./views/LoginView.vue'), meta: { guest: true } },
  { path: '/register', component: () => import('./views/RegisterView.vue'), meta: { guest: true } },
  { path: '/', component: () => import('./views/HomeView.vue') },
  { path: '/profile', component: () => import('./views/ProfileView.vue'), meta: { section: 'you', path: () => [{ label: 'You' }, { label: 'Account' }] } },
  {
    path: '/users/:username',
    component: () => import('./views/UserView.vue'),
    props: true,
    meta: { section: 'users', path: (r) => [{ label: 'Users', to: session.user?.isAdmin && '/admin/users' }, { label: r.params.username }] },
  },
  { path: '/admin/users', component: () => import('./views/AdminUsersView.vue'), meta: { admin: true, section: 'users', path: step('Users') } },
  { path: '/spaces/new', component: () => import('./views/SpaceNewView.vue'), meta: { admin: true, path: step('New space') } },
  { path: '/organizations/new', component: () => import('./views/OrgNewView.vue'), meta: { admin: true, path: step('New organization') } },
  { path: '/organizations', redirect: '/' },
  // Addresses from before pages had paths. The numbers are permanent, so they
  // lead to wherever the page is now.
  { path: '/spaces', redirect: '/' },
  { path: '/spaces/:key', redirect: (to) => `/${to.params.key}` },
  { path: '/spaces/:key/settings', redirect: (to) => ({ path: `/${to.params.key}`, query: { action: 'settings' } }) },
  {
    path: '/spaces/:oldKey/pages/:id(\\d+)/:action(edit|history)?/:version(\\d+)?',
    component: () => import('./views/NotFoundView.vue'),
    meta: { path: step('Not found') },
    beforeEnter: async ({ params: { id, action, version }, query, hash }) => {
      const page = await api.get(`/pages/${id}`).catch(() => null)
      return !page || { path: page.path, query: version ? { version, ...query } : action ? { action } : {}, hash }
    },
  },
  // Everything else is a path in the tree: an organization if there is one, a
  // space, then its pages. What to do there is in the query, so it can't be mistaken for a page's name.
  { path: '/:key(~?[A-Za-z0-9][\\w.-]*)/:path(.*)*', component: () => import('./views/NodeView.vue'), meta: { path: actionSteps } },
  { path: '/:rest(.*)*', component: () => import('./views/NotFoundView.vue'), meta: { path: step('Not found') } },
]

export const router = createRouter({ history: createWebHistory(), routes })

const loginRoute = (from) => ({ path: '/login', query: from === '/' ? {} : { redirect: from } })

router.beforeEach(async (to) => {
  await loadSession()
  if (to.meta.guest) return session.user ? '/' : true
  if (!session.user) return loginRoute(to.fullPath)
  if (to.meta.admin && !session.user.isAdmin) return '/'
  return true
})

// The session expired or was revoked while the app was open.
setUnauthorizedHandler(() => {
  if (!session.user) return
  session.user = null
  router.push(loginRoute(router.currentRoute.value.fullPath))
})
