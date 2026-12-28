<script setup>
import { computed, onMounted, ref, watch, watchEffect } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, node } from '../api'
import { openTop } from '../openSpace'
import { nodePath, pageNames, useAction } from '../util'
import OrgOverview from './OrgOverview.vue'
import OrgSettings from './OrgSettings.vue'
import SpaceNewView from './SpaceNewView.vue'
import SpaceView from './SpaceView.vue'

// The first step of a path is an organization or a space, and only the API knows
// which. This view is remounted when that step changes.
const route = useRoute()
const router = useRouter()
const { key } = route.params
const top = ref(null)

const { error, run: load } = useAction(async () => {
  const found = await api.get(node(`/${key}`, '?recursive'))
  // Written differently. A space does the same for itself, as it may have moved.
  if (found.type === 'organization' && found.path !== `/${key}`) {
    await router.replace({ path: found.path + nodePath(route).slice(key.length + 1), query: route.query, hash: route.hash })
  }
  top.value = found
})
onMounted(load)

const org = computed(() => top.value?.organization ?? null)
const spaces = computed(() => (org.value ? top.value.children.map((c) => c.space) : []))
watchEffect(() => { openTop.value = { base: `/${key}`, org: org.value, spaces: spaces.value, error: error.value } })

// The space the address is in, or null at the organization itself.
const base = computed(() => {
  if (!org.value) return `/${key}`
  const [name] = pageNames(route)
  return name ? `/${key}/${name}` : null
})
// Its spaces may have changed since the last look.
watch(base, (b) => { if (!b) load() })
</script>

<template>
  <main v-if="error" class="page">
    <h1>Can't open this space</h1>
    <p class="muted">{{ error === 'Not found' ? `There is no space "${key}", or you don't have access to it.` : error }}</p>
    <RouterLink to="/">Back to spaces</RouterLink>
  </main>
  <template v-else-if="top">
    <SpaceView v-if="base" :key="base" :base="base" :loaded="org ? null : top" />
    <template v-else>
      <p v-if="['new', 'settings'].includes(route.query.action) && org.role !== 'admin'" class="alert fatal">Only organization admins can do that.</p>
      <SpaceNewView v-else-if="route.query.action === 'new'" :org="org" />
      <OrgSettings v-else-if="route.query.action === 'settings'" :org="org" :spaces="spaces" @changed="load" />
      <OrgOverview v-else :org="org" :spaces="spaces" />
    </template>
  </template>
</template>
