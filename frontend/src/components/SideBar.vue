<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useOpen } from '../openSpace'
import { isMine, session } from '../session'
import { forgetSpaces, loadSpaces, orgs, spaces } from '../spaces'
import { forgetUsers } from '../users'
import { canEdit } from '../util'
import PageTree from './PageTree.vue'
import UsersBar from './UsersBar.vue'
import YouBar from './YouBar.vue'

// On every signed-in screen, and about what is on it: the pages of the open
// space, the spaces of an organization, the users in the Users section, your own things in the You section, and
// everything at the root.
const route = useRoute()
const { path, top, open, atOrg } = useOpen(route)
// On phones the sidebar is folded behind a Menu button.
const shown = ref(false)
watch(() => route.fullPath, () => { shown.value = false })

const loading = computed(() => path.value && !atOrg.value && !top.value?.error && !open.value?.space && !open.value?.error)
const atRoot = computed(() => !loading.value && !atOrg.value && !open.value?.space && !route.meta.section)

const current = computed(() => open.value.pages.find((p) => p.path === path.value)?.id)
const atAction = (action) => route.query.action === action && (atOrg.value || path.value === open.value?.base)

// Organizations as folders with their spaces inside, in the form of a page tree.
const rootTree = computed(() => [
  ...orgs.value.map((o) => ({ id: `org ${o.key}`, parentId: null, title: o.name, path: o.path })),
  ...spaces.value.map((s) => ({ id: s.id, parentId: s.organization ? `org ${s.organization.key}` : null, title: s.name, path: s.path })),
])

// Spaces may have been added, renamed or shared since the last look.
watch([atRoot, () => route.path], () => { if (atRoot.value) loadSpaces() }, { immediate: true })
// Signed out: the next user may not be allowed to see any of this.
onUnmounted(() => { forgetSpaces(); forgetUsers() })
</script>

<template>
  <aside>
    <button type="button" class="menu" :aria-expanded="shown" aria-controls="side" @click="shown = !shown">Menu</button>
    <div id="side" :class="{ shown }">
      <template v-if="open?.space">
        <YouBar v-if="isMine(open.space)" />
        <RouterLink v-else :to="open.space.path" class="space-title">
          <span class="space-key" :class="{ personal: open.space.owner }">{{ open.space.key }}</span>
          <strong>{{ open.space.name }}</strong>
        </RouterLink>
        <div class="tree-head">
          <span>Pages</span>
          <RouterLink v-if="canEdit(open.space)" :to="`${open.space.path}?action=new`">New page</RouterLink>
        </div>
        <PageTree v-if="open.pages.length" :pages="open.pages" :current="current" />
        <p v-else class="muted">No pages yet.</p>
        <div class="space-links">
          <RouterLink :to="`${open.space.path}?action=comments`" :class="{ on: atAction('comments') }">Comments</RouterLink>
          <RouterLink v-if="open.space.role === 'admin'" :to="`${open.space.path}?action=settings`" class="settings-link" :class="{ on: atAction('settings') }">
            Space settings
          </RouterLink>
        </div>
      </template>
      <template v-else-if="atOrg">
        <RouterLink :to="top.org.path" class="space-title">
          <span class="space-key">{{ top.org.key }}</span>
          <strong>{{ top.org.name }}</strong>
        </RouterLink>
        <div class="tree-head">
          <span>Spaces</span>
          <RouterLink v-if="top.org.role === 'admin'" :to="`${top.org.path}?action=new`">New space</RouterLink>
        </div>
        <ul v-if="top.spaces.length" class="tree">
          <li v-for="s in top.spaces" :key="s.id"><RouterLink :to="s.path" :title="s.name">{{ s.name }}</RouterLink></li>
        </ul>
        <p v-else class="muted">No spaces yet.</p>
        <div v-if="top.org.role === 'admin'" class="space-links">
          <RouterLink :to="`${top.org.path}?action=settings`" class="settings-link" :class="{ on: atAction('settings') }">
            Organization settings
          </RouterLink>
        </div>
      </template>
      <UsersBar v-else-if="route.meta.section === 'users'" />
      <YouBar v-else-if="route.meta.section === 'you'" />
      <template v-else-if="atRoot">
        <div class="tree-head">
          <span>{{ orgs?.length ? 'Organizations' : 'Spaces' }}</span>
          <RouterLink v-if="session.user?.isAdmin" to="/spaces/new">New space</RouterLink>
        </div>
        <PageTree v-if="orgs?.length" :pages="rootTree" contents="Spaces" />
        <ul v-else-if="spaces?.length" class="tree">
          <li v-for="s in spaces" :key="s.id"><RouterLink :to="s.path" :title="s.name">{{ s.name }}</RouterLink></li>
        </ul>
        <p v-else-if="spaces" class="muted">No spaces yet.</p>
      </template>
    </div>
  </aside>
</template>
