<script setup>
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, node } from '../api'
import { flash } from '../flash'
import { canEdit, formatDate, useAction } from '../util'
import MarkdownBody from '../components/MarkdownBody.vue'
import TextDiff from '../components/TextDiff.vue'

const props = defineProps({ path: { type: String, required: true }, version: { type: String, required: true }, from: String })
const router = useRouter()
const space = inject('space')
const reloadPages = inject('reloadPages')

const page = ref(null)
const revisions = ref([]) // newest first
const loaded = reactive({}) // full revisions by version number
const loadError = ref('')
const showPage = ref(false)

// The URL holds both versions, so a comparison can be shared as a link.
const to = computed(() => Number(props.version))
const base = computed(() => {
  const n = Number(props.from)
  return Number.isInteger(n) && n > 0 && n < to.value ? n : to.value - 1 // 0: nothing before it
})
const current = computed(() => loaded[to.value])
const previous = computed(() => loaded[base.value])
const isCurrent = computed(() => to.value === page.value?.version)
const unchanged = computed(() =>
  previous.value.title === current.value.title && previous.value.content === current.value.content)

const show = (version, compareWith) =>
  router.replace({ path: props.path, query: compareWith ? { version, from: compareWith } : { version } })

async function attempt(fn) {
  try {
    await fn()
  } catch (e) {
    loadError.value = e.message
  }
}
onMounted(() => attempt(async () => {
  [page.value, revisions.value] = await Promise.all([api.get(node(props.path)), api.get(node(props.path, '?history'))])
}))
watch([base, to], (versions) => attempt(async () => {
  loadError.value = ''
  await Promise.all(versions.filter((v) => v && !loaded[v]).map(async (v) => {
    loaded[v] = await api.get(node(props.path, `?version=${v}`))
  }))
}), { immediate: true })

// Restoring is an ordinary save: it adds a version and keeps the page's place in the tree.
const { busy, error: restoreError, run: restore } = useAction(async () => {
  const { title, content, version } = current.value
  const { path } = await api.put(node(props.path), { title, content, version: page.value.version })
  await router.push(path)
  await reloadPages()
  flash(`"${title}" restored to version ${version}`)
})
</script>

<template>
  <main class="doc">
    <div v-if="loadError">
      <h1>Can't open this version</h1>
      <p class="muted">{{ loadError === 'Not found' ? 'It does not exist, or you may not have access to it.' : loadError }}</p>
      <RouterLink :to="`${path}?action=history`">Page history</RouterLink>
    </div>
    <template v-else-if="page && current">
      <div class="page-head">
        <h1>Version {{ to }}<template v-if="isCurrent"> (current)</template></h1>
        <button v-if="canEdit(space) && !isCurrent" class="primary" :disabled="busy" @click="restore()">Restore this version</button>
      </div>
      <p class="byline">
        Saved by <RouterLink :to="`/users/${current.author.username}`">{{ current.author.displayName }}</RouterLink>
        on {{ formatDate(current.createdAt) }}.
      </p>
      <p v-if="restoreError" class="alert" role="alert">{{ restoreError }}</p>

      <div class="version-bar">
        <label class="inline">Version
          <select :value="to" @change="show($event.target.value)">
            <option v-for="r in revisions" :key="r.version" :value="r.version">{{ r.version }} · {{ formatDate(r.createdAt) }}</option>
          </select>
        </label>
        <label v-if="base" class="inline">Compared with
          <select :value="base" @change="show(to, $event.target.value)">
            <option v-for="r in revisions.filter((r) => r.version < to)" :key="r.version" :value="r.version">{{ r.version }} · {{ formatDate(r.createdAt) }}</option>
          </select>
        </label>
        <div v-if="base" class="tabs">
          <button type="button" :aria-pressed="!showPage" @click="showPage = false">Changes</button>
          <button type="button" :aria-pressed="showPage" @click="showPage = true">Page</button>
        </div>
      </div>

      <article v-if="showPage || !base">
        <h1>{{ current.title }}</h1>
        <MarkdownBody v-if="current.content.trim()" :source="current.content" />
        <p v-else class="muted">This version has no content.</p>
      </article>
      <template v-else-if="previous">
        <p v-if="unchanged" class="empty">The title and text are the same in both versions. The page may have been moved to another parent.</p>
        <template v-if="previous.title !== current.title">
          <h2>Title</h2>
          <TextDiff :before="previous.title" :after="current.title" />
        </template>
        <template v-if="previous.content !== current.content">
          <h2>Text</h2>
          <TextDiff :before="previous.content" :after="current.content" />
        </template>
      </template>
    </template>
  </main>
</template>
