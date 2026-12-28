<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { openSpace } from '../openSpace'
import { isMine, session } from '../session'
import { loadSpaces, spaces } from '../spaces'
import { forgetUsers } from '../users'
import { canEdit, pageNames, pageTrail, spacePath } from '../util'
import PageTree from './PageTree.vue'
import UsersBar from './UsersBar.vue'
import YouBar from './YouBar.vue'

// On every signed-in screen, and about what is on it: the pages of the open
// space, the users in the Users section, your own things in the You section, and
// the spaces at the root.
const route = useRoute()
const open = computed(() => (route.params.key && openSpace.value?.key === route.params.key ? openSpace.value : null))
// On phones the sidebar is folded behind a Menu button.
const shown = ref(false)
watch(() => route.fullPath, () => { shown.value = false })

const loading = computed(() => route.params.key && !open.value?.space && !open.value?.error)
const atRoot = computed(() => !loading.value && !open.value?.space && !route.meta.section)

const current = computed(() => {
  const path = [spacePath(open.value.space), ...pageNames(route)].join('/')
  return pageTrail(open.value.pages, path).find((p) => p.path === path)?.id
})
const inSettings = computed(() => route.query.action === 'settings' && !pageNames(route).length)

// Spaces may have been added, renamed or shared since the last look.
watch([atRoot, () => route.path], () => { if (atRoot.value) loadSpaces() }, { immediate: true })
// Signed out: the next user may not be allowed to see any of this.
onUnmounted(() => { spaces.value = null; forgetUsers() })
</script>

<template>
  <aside>
    <button type="button" class="menu" :aria-expanded="shown" aria-controls="side" @click="shown = !shown">Menu</button>
    <div id="side" :class="{ shown }">
      <template v-if="open?.space">
        <YouBar v-if="isMine(open.space)" />
        <RouterLink v-else :to="spacePath(open.space)" class="space-title">
          <span class="space-key" :class="{ personal: open.space.owner }">{{ open.space.key }}</span>
          <strong>{{ open.space.name }}</strong>
        </RouterLink>
        <div class="tree-head">
          <span>Pages</span>
          <RouterLink v-if="canEdit(open.space)" :to="`${spacePath(open.space)}?action=new`">New page</RouterLink>
        </div>
        <PageTree v-if="open.pages.length" :pages="open.pages" :current="current" />
        <p v-else class="muted">No pages yet.</p>
        <RouterLink v-if="open.space.role === 'admin'" :to="`${spacePath(open.space)}?action=settings`" class="settings-link" :class="{ on: inSettings }">
          Space settings
        </RouterLink>
      </template>
      <UsersBar v-else-if="route.meta.section === 'users'" />
      <YouBar v-else-if="route.meta.section === 'you'" />
      <template v-else-if="atRoot">
        <div class="tree-head">
          <span>Spaces</span>
          <RouterLink v-if="session.user?.isAdmin" to="/spaces/new">New space</RouterLink>
        </div>
        <ul v-if="spaces?.length" class="tree">
          <li v-for="s in spaces" :key="s.id"><RouterLink :to="spacePath(s)" :title="s.name">{{ s.name }}</RouterLink></li>
        </ul>
        <p v-else-if="spaces" class="muted">No spaces yet.</p>
      </template>
    </div>
  </aside>
</template>
