<script>
import { ref } from 'vue'

// Which folders are open, by page ID. Shared by every list and kept while the
// app is loaded, so going into a page and back finds them as they were left.
const opened = ref(new Set())
</script>

<script setup>
import { computed } from 'vue'

// The pages directly inside a page, or at the top of a space when parentId is
// null. Pages with subpages open in place, like an accordion, to any depth.
const props = defineProps({
  pages: { type: Array, required: true },
  parentId: { type: Number, default: null },
})
const items = computed(() => props.pages.filter((p) => p.parentId === props.parentId)
  .map((p) => ({ ...p, count: props.pages.filter((c) => c.parentId === p.id).length })))

function toggle(id) {
  if (!opened.value.delete(id)) opened.value.add(id)
}
</script>

<template>
  <ul class="page-list">
    <li v-for="p in items" :key="p.id">
      <div v-if="p.count" class="row">
        <button type="button" class="grow" :aria-expanded="opened.has(p.id)" @click="toggle(p.id)">
          <svg class="chevron" viewBox="0 0 10 10" width="10" height="10" aria-hidden="true"><path d="M3 1.5 7 5 3 8.5" fill="none" stroke="currentColor" stroke-width="1.6" /></svg>
          <svg viewBox="0 0 20 20" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" aria-hidden="true">
            <path d="M2.5 5a1 1 0 0 1 1-1h4l2 2.2h7a1 1 0 0 1 1 1V15a1 1 0 0 1-1 1h-13a1 1 0 0 1-1-1z" />
          </svg>
          <span class="grow">{{ p.title }}</span>
          <span class="muted">{{ p.count }} {{ p.count === 1 ? 'subpage' : 'subpages' }}</span>
        </button>
        <RouterLink :to="p.path" class="open" :aria-label="`Open ${p.title}`">Open</RouterLink>
      </div>
      <RouterLink v-else :to="p.path" class="row">
        <span class="chevron"></span>
        <svg viewBox="0 0 20 20" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" aria-hidden="true">
          <path d="M5 2.5h6.5L15 6v11.5H5zM11.5 2.5V6H15" />
        </svg>
        <span class="grow">{{ p.title }}</span>
      </RouterLink>
      <PageList v-if="p.count && opened.has(p.id)" :pages="pages" :parent-id="p.id" />
    </li>
  </ul>
</template>
