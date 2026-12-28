<script setup>
import { computed, onMounted, provide, ref, watch, watchEffect } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, node } from '../api'
import { openSpace } from '../openSpace'
import { nodePath, useAction } from '../util'
import PageEditor from './PageEditor.vue'
import PageHistory from './PageHistory.vue'
import PageVersion from './PageVersion.vue'
import PageView from './PageView.vue'
import SpaceComments from './SpaceComments.vue'
import SpaceOverview from './SpaceOverview.vue'
import SpaceSettings from './SpaceSettings.vue'

const route = useRoute()
const router = useRouter()
// This view is remounted when base, the space's address, changes. loaded is the
// API's answer for it, if it was fetched already.
const props = defineProps({ base: { type: String, required: true }, loaded: { type: Object, default: null } })
const { base } = props
const space = ref(null)
const pages = ref([])

async function reloadPages() {
  const root = await api.get(node(base, '?recursive'))
  pages.value = root.children
  return root
}
const { error, run: load } = useAction(async () => {
  const root = props.loaded ?? await reloadPages()
  // An old address of a space that has moved, or written differently.
  if (root.path !== base) return router.replace({ path: root.path + path.value.slice(base.length), query: route.query, hash: route.hash })
  pages.value = root.children
  space.value = root.space
})
onMounted(load)
watchEffect(() => { openSpace.value = { base, space: space.value, pages: pages.value, error: error.value } })

provide('space', space)
provide('pages', pages)
provide('reloadPages', reloadPages)

// The address bar names a page, or the space itself.
const path = computed(() => nodePath(route))
const isPage = computed(() => path.value !== base)
const page = computed(() => pages.value.find((p) => p.path === path.value))
const missing = ref('')

// Not in the tree: it may be an old address, written differently, or a page
// someone just added. The API knows where it leads.
watch([path, space], async () => {
  missing.value = ''
  if (!space.value || !isPage.value || page.value) return
  const wanted = path.value
  try {
    const { path: canonical } = await api.get(node(wanted))
    await reloadPages()
    if (path.value === wanted && canonical !== wanted) await router.replace({ path: canonical, query: route.query, hash: route.hash })
  } catch (e) {
    if (path.value === wanted) missing.value = e.message
  }
})

const view = computed(() => {
  const { kaizen, ...query } = route.query // kaizen only filters comments, in place
  const { action, version, from } = query
  if (isPage.value && !page.value) return null
  const key = router.resolve({ path: route.path, query, hash: route.hash }).fullPath
  if (action === 'new') return { is: PageEditor, key, props: { parent: path.value } }
  if (!isPage.value) return { is: { settings: SpaceSettings, comments: SpaceComments }[action] ?? SpaceOverview, key }
  const props = { path: path.value }
  if (version) return { is: PageVersion, key: `versions of ${path.value}`, props: { ...props, version, from } } // switches in place
  return { is: { edit: PageEditor, history: PageHistory }[action] ?? PageView, key, props }
})
</script>

<template>
  <main v-if="error" class="page">
    <h1>Can't open this space</h1>
    <p class="muted">{{ error === 'Not found' ? `There is no space "${base.slice(1)}", or you don't have access to it.` : error }}</p>
    <RouterLink to="/">Back to spaces</RouterLink>
  </main>
  <main v-else-if="missing" class="doc">
    <h1>Can't open this page</h1>
    <p class="muted">{{ missing === 'Not found' ? 'There is nothing at this path. The page may have been deleted.' : missing }}</p>
  </main>
  <component :is="view.is" v-else-if="space && view" :key="view.key" v-bind="view.props" />
</template>
