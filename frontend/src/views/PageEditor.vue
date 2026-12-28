<script setup>
import { computed, inject, onBeforeUnmount, onMounted, ref } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRouter } from 'vue-router'
import { api, node } from '../api'
import { flash } from '../flash'
import { session } from '../session'
import { canEdit, flattenTree, parentPath, spacePath, useAction } from '../util'
import MarkdownBody from '../components/MarkdownBody.vue'

const props = defineProps({ path: String, parent: String }) // a page to edit, or where to add one
const router = useRouter()
const space = inject('space')
const pages = inject('pages')
const reloadPages = inject('reloadPages')

const form = ref(null)
const preview = ref(false)
let saved = ''
const snapshot = () => JSON.stringify(form.value)

const { error: loadError, run: load } = useAction(async () => {
  if (props.path) {
    const { path, title, content, version } = await api.get(node(props.path))
    form.value = { title, content, parent: parentPath(path), version }
  } else {
    form.value = { title: '', content: '', parent: props.parent }
  }
  saved = snapshot()
})

// A page cannot be moved below itself, so its own branch is left out.
const parentOptions = computed(() => flattenTree(pages.value, props.path))

const { busy, error, run: save } = useAction(async () => {
  const page = props.path
    ? await api.put(node(props.path), form.value)
    : await api.post(node(form.value.parent), form.value)
  saved = snapshot()
  await router.push(page.path)
  await reloadPages()
  flash(props.path ? `Changes to "${page.title}" saved` : `Page "${page.title}" created`)
})

// Don't lose unsaved work. An expired session has to be let through to /login.
const dirty = () => form.value && snapshot() !== saved
const guard = () => !session.user || !dirty() || confirm('Leave without saving your changes?')
onBeforeRouteLeave(guard)
onBeforeRouteUpdate(guard)
const beforeUnload = (e) => { if (dirty()) e.preventDefault() }

onMounted(() => { load(); addEventListener('beforeunload', beforeUnload) })
onBeforeUnmount(() => removeEventListener('beforeunload', beforeUnload))
</script>

<template>
  <main class="doc">
    <p v-if="!canEdit(space)" class="alert">You have view-only access to this space.</p>
    <p v-else-if="loadError" class="alert" role="alert">{{ loadError }}</p>
    <form v-else-if="form" class="stack editor" @submit.prevent="save()">
      <input v-model="form.title" class="title-input" required maxlength="200" placeholder="Page title" aria-label="Page title" :autofocus="!path" />
      <label class="inline">Parent page
        <select v-model="form.parent">
          <option :value="spacePath(space)">None (top level)</option>
          <option v-for="p in parentOptions" :key="p.id" :value="p.path">{{ '\u00a0\u00a0\u00a0'.repeat(p.depth) + p.title }}</option>
        </select>
      </label>
      <div class="tabs">
        <button type="button" :aria-pressed="!preview" @click="preview = false">Write</button>
        <button type="button" :aria-pressed="preview" @click="preview = true">Preview</button>
        <span class="muted">Markdown</span>
      </div>
      <textarea v-show="!preview" v-model="form.content" class="mono" rows="22" aria-label="Page content" placeholder="Write in Markdown"></textarea>
      <div v-if="preview" class="preview"><MarkdownBody :source="form.content" /></div>
      <p v-if="error" class="alert" role="alert">{{ error }}</p>
      <div class="actions">
        <button class="primary" :disabled="busy">{{ path ? 'Save changes' : 'Create page' }}</button>
        <RouterLink :to="path || form.parent" class="button">Cancel</RouterLink>
      </div>
    </form>
  </main>
</template>
