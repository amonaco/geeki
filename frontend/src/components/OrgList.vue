<script>
import { ref } from 'vue'

// Which organizations are open, by key. Kept while the app is loaded.
const opened = ref(new Set())
</script>

<script setup>
import { spacesIn } from '../spaces'
import SpaceList from './SpaceList.vue'

// Organizations open in place to show their spaces, like an accordion.
defineProps({ orgs: { type: Array, required: true } })

function toggle(key) {
  if (!opened.value.delete(key)) opened.value.add(key)
}
const count = (org) => {
  const n = spacesIn(org).length
  return n === 1 ? '1 space' : `${n} spaces`
}
</script>

<template>
  <ul class="page-list orgs">
    <li v-for="o in orgs" :key="o.id">
      <div class="row">
        <button type="button" class="grow" :aria-expanded="opened.has(o.key)" @click="toggle(o.key)">
          <svg class="chevron" viewBox="0 0 10 10" width="10" height="10" aria-hidden="true"><path d="M3 1.5 7 5 3 8.5" fill="none" stroke="currentColor" stroke-width="1.6" /></svg>
          <span class="grow"><strong>{{ o.name }}</strong><span v-if="o.description" class="muted clamp">{{ o.description }}</span></span>
          <span class="muted">{{ count(o) }}</span>
        </button>
        <RouterLink :to="o.path" class="open" :aria-label="`Open ${o.name}`">Open</RouterLink>
      </div>
      <template v-if="opened.has(o.key)">
        <SpaceList v-if="spacesIn(o).length" :spaces="spacesIn(o)" />
        <p v-else class="muted none">No spaces here yet.</p>
      </template>
    </li>
  </ul>
</template>
