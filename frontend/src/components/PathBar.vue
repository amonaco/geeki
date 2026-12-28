<script setup>
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import { openSpace } from '../openSpace'
import { isMine } from '../session'
import { pageNames, pageTrail, spacePath } from '../util'

const route = useRoute()

// Where the user is, from the root down: Geeki > Space > Page > Subpage. Their
// own space and account are together: Geeki > You > Space, Geeki > You > Account.
// Screens that are not a space or page add their own steps through meta.path.
const steps = computed(() => {
  const out = [{ label: 'Geeki', to: '/' }]
  const { key, space, pages } = openSpace.value ?? {}
  if (route.params.key && key === route.params.key && space) {
    if (isMine(space)) out.push({ label: 'You' }, { label: 'Space', to: spacePath(space) })
    else out.push({ label: space.name, to: spacePath(space) })
    const path = [spacePath(space), ...pageNames(route)].join('/')
    for (const p of pageTrail(pages, path)) out.push({ label: p.title, to: p.path })
  }
  return out.concat(route.meta.path?.(route) ?? [])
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
