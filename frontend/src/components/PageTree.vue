<script setup>
import { computed, ref, watch } from 'vue'
import { flattenTree } from '../util'

const props = defineProps({
  pages: { type: Array, required: true },
  current: { type: Number, default: null },
  contents: { type: String, default: 'Subpages' }, // what is inside a folder
})
const collapsed = ref(new Set())
const parents = computed(() => new Map(props.pages.map((p) => [p.id, p.parentId])))

const visible = computed(() => {
  let hideBelow = Infinity
  return flattenTree(props.pages).filter((p) => {
    if (p.depth > hideBelow) return false
    hideBelow = collapsed.value.has(p.id) ? p.depth : Infinity
    return true
  })
})

function toggle(id) {
  if (!collapsed.value.delete(id)) collapsed.value.add(id)
}

// Always reveal the current page.
watch([() => props.current, parents], () => {
  for (let id = parents.value.get(props.current); id; id = parents.value.get(id)) collapsed.value.delete(id)
}, { immediate: true })
</script>

<template>
  <ul class="tree">
    <li v-for="p in visible" :key="p.id" :class="{ on: p.id === current }" :style="{ paddingLeft: p.depth * 16 + 'px' }">
      <button v-if="p.hasChildren" class="twisty" :class="{ open: !collapsed.has(p.id) }"
        :aria-expanded="!collapsed.has(p.id)" :aria-label="`${contents} of ${p.title}`" @click="toggle(p.id)">
        <svg viewBox="0 0 10 10" width="10" height="10"><path d="M3 1.5 7 5 3 8.5" fill="none" stroke="currentColor" stroke-width="1.6" /></svg>
      </button>
      <span v-else class="twisty"></span>
      <RouterLink :to="p.path" :title="p.title">{{ p.title }}</RouterLink>
    </li>
  </ul>
</template>
