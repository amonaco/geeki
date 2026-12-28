<script setup>
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useOpen } from '../openSpace'
import { isMine } from '../session'
import { pageTrail } from '../util'

const route = useRoute()
const { path, top, open, atOrg } = useOpen(route)

// Where the user is, from the root down: Geeki > Space > Page > Subpage, with the
// organization before the space if it has one. Their
// own space and account are together: Geeki > You > Space, Geeki > You > Account.
// Screens that are not a space or page add their own steps through meta.path.
const steps = computed(() => {
  const out = [{ label: 'Geeki', to: '/' }]
  const { space, pages } = open.value ?? {}
  if (top.value?.org) out.push({ label: top.value.org.name, to: top.value.org.path })
  if (space) {
    if (isMine(space)) out.push({ label: 'You' }, { label: 'Space', to: space.path })
    else out.push({ label: space.name, to: space.path })
    for (const p of pageTrail(pages, path.value)) out.push({ label: p.title, to: p.path })
  }
  return out.concat(route.meta.path?.(route, atOrg.value) ?? [])
})

watch(steps, (s) => { document.title = s.map((step) => step.label).reverse().join(' · ') }, { immediate: true })
</script>

<template>
  <nav class="path" aria-label="Path">
    <ol>
      <li v-for="(s, i) in steps" :key="i">
        <span v-if="i === steps.length - 1" class="here" aria-current="page" :title="s.label">{{ s.label }}</span>
        <RouterLink v-else-if="s.to" :to="s.to" :title="s.label">{{ s.label }}</RouterLink>
        <span v-else>{{ s.label }}</span>
      </li>
    </ol>
  </nav>
</template>
