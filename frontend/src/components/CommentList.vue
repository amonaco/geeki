<script setup>
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, node } from '../api'
import { flash } from '../flash'
import { useAction } from '../util'
import CommentForm from './CommentForm.vue'
import CommentItem from './CommentItem.vue'

// The comments on a page, or on all pages of a space.
const props = defineProps({ path: { type: String, required: true }, ofSpace: Boolean })
const route = useRoute()
const router = useRouter()
const url = node(props.path).replace('/tree', '/comments')
const comments = ref(null)

const { error, run: load } = useAction(async () => {
  const list = await api.get(url)
  comments.value = props.ofSpace ? list.reverse() : list
})

// The filter is in the address, so it can be bookmarked: ?kaizen
const onlyKaizen = computed(() => 'kaizen' in route.query)
const kaizen = computed(() => comments.value.filter((c) => c.kaizen))
const shown = computed(() => (onlyKaizen.value ? kaizen.value : comments.value))
function filter(on) {
  const { kaizen: _, ...query } = route.query
  return router.replace({ query: on ? { ...query, kaizen: null } : query, hash: route.hash })
}

async function add(form) {
  await api.post(url, form)
  flash(form.kaizen ? 'Kaizenment added' : 'Comment added')
  if (onlyKaizen.value && !form.kaizen) await filter(false) // or it would not be shown
  await load()
}
onMounted(async () => {
  await load()
  await nextTick()
  if (/^#comment-\d+$/.test(route.hash)) document.querySelector(route.hash)?.scrollIntoView({ block: 'center' })
})
</script>

<template>
  <section class="comments" :class="{ 'of-space': ofSpace }">
    <h2 v-if="!ofSpace">Comments</h2>
    <p v-if="error" class="alert" role="alert">{{ error }}</p>
    <template v-if="comments">
      <div v-if="comments.length" class="tabs" role="group" aria-label="Filter comments">
        <button type="button" :aria-pressed="!onlyKaizen" @click="filter(false)">All ({{ comments.length }})</button>
        <button type="button" :aria-pressed="onlyKaizen" @click="filter(true)">Kaizenments ({{ kaizen.length }})</button>
      </div>
      <ul v-if="shown.length"><CommentItem v-for="c in shown" :key="c.id" :comment="c" :show-page="ofSpace" @changed="load()" /></ul>
      <p v-else class="muted">{{ comments.length ? 'No kaizenments.' : 'No comments yet.' }}</p>
      <CommentForm v-if="!ofSpace" :save="add" />
    </template>
  </section>
</template>
