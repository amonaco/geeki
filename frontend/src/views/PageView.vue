<script setup>
import { computed, inject, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, node } from '../api'
import { flash } from '../flash'
import { canEdit, formatDate, parentPath, useAction } from '../util'
import MarkdownBody from '../components/MarkdownBody.vue'
import CommentList from '../components/CommentList.vue'
import PageList from '../components/PageList.vue'

const props = defineProps({ path: { type: String, required: true } })
const router = useRouter()
const space = inject('space')
const pages = inject('pages')
const reloadPages = inject('reloadPages')
const page = ref(null)

const { error, run: load } = useAction(async () => {
  const p = await api.get(node(props.path))
  page.value = p
  // Someone else added, renamed or moved it since the tree was loaded.
  const known = pages.value.find((n) => n.id === p.id)
  if (known?.title !== p.title || known.path !== p.path) await reloadPages()
  if (p.path !== props.path) await router.replace(p.path)
})
onMounted(load)

const children = computed(() => pages.value.filter((p) => p.parentId === page.value?.id))

const { busy, error: deleteError, run: remove } = useAction(async () => {
  const note = children.value.length ? ' Its subpages will move up one level.' : ''
  if (!confirm(`Delete "${page.value.title}"?${note} Its history and comments will be deleted too. This can't be undone.`)) return
  const { title } = page.value
  await api.delete(node(props.path))
  await router.push(parentPath(props.path))
  await reloadPages()
  flash(`Page "${title}" deleted`)
})
</script>

<template>
  <main class="doc">
    <div v-if="error">
      <h1>Can't open this page</h1>
      <p class="muted">{{ error === 'Not found' ? 'It may have been deleted, or you may not have access to it.' : error }}</p>
    </div>
    <article v-else-if="page">
      <div class="page-head">
        <h1>{{ page.title }}</h1>
        <div class="actions">
          <RouterLink v-if="canEdit(space)" :to="`${path}?action=edit`" class="button primary">Edit</RouterLink>
          <RouterLink v-if="canEdit(space)" :to="`${path}?action=new`" class="button">Add subpage</RouterLink>
          <RouterLink :to="`${path}?action=history`" class="button">History</RouterLink>
          <button v-if="canEdit(space)" class="danger" :disabled="busy" @click="remove()">Delete</button>
        </div>
      </div>
      <p class="byline">
        Created by <RouterLink :to="`/users/${page.createdBy.username}`">{{ page.createdBy.displayName }}</RouterLink>.
        Last updated by <RouterLink :to="`/users/${page.updatedBy.username}`">{{ page.updatedBy.displayName }}</RouterLink>
        on {{ formatDate(page.updatedAt) }}.
      </p>
      <p v-if="deleteError" class="alert" role="alert">{{ deleteError }}</p>
      <MarkdownBody v-if="page.content.trim()" :source="page.content" />
      <p v-else class="muted">This page has no content yet.</p>
      <template v-if="children.length">
        <h2 class="subpages">Subpages</h2>
        <PageList :pages="pages" :parent-id="page.id" />
      </template>
      <CommentList :path="page.path" />
    </article>
  </main>
</template>
