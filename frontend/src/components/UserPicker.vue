<script setup>
import { onBeforeUnmount, ref, watch } from 'vue'
import { api } from '../api'
import UserAvatar from './UserAvatar.vue'

const props = defineProps({ exclude: { type: Array, default: () => [] } })
const picked = defineModel({ type: Object, default: null })
const query = ref('')
const results = ref([])
const searched = ref(false)
let timer
let latest = 0

watch(query, (q) => {
  clearTimeout(timer)
  const id = ++latest // ignore answers to earlier keystrokes
  results.value = []
  searched.value = false
  if (!q.trim()) return
  timer = setTimeout(async () => {
    try {
      const users = await api.get('/users?q=' + encodeURIComponent(q))
      if (id !== latest) return
      results.value = users.filter((u) => !props.exclude.includes(u.id))
      searched.value = true
    } catch { /* the next keystroke retries */ }
  }, 200)
})
onBeforeUnmount(() => clearTimeout(timer))

function pick(user) {
  picked.value = user
  query.value = ''
}
</script>

<template>
  <div class="picker">
    <div v-if="picked" class="picked">
      <UserAvatar :user="picked" /> {{ picked.displayName }}
      <button type="button" class="link" @click="picked = null">Change</button>
    </div>
    <template v-else>
      <input v-model="query" placeholder="Search by name or username" aria-label="Find a person" @keydown.enter.prevent="results[0] && pick(results[0])" />
      <ul v-if="results.length" class="results">
        <li v-for="u in results" :key="u.id">
          <button type="button" @click="pick(u)"><UserAvatar :user="u" /> {{ u.displayName }} <span class="muted">{{ u.username }}</span></button>
        </li>
      </ul>
      <div v-else-if="searched" class="results muted none">No one else matches "{{ query }}".</div>
    </template>
  </div>
</template>
