<script setup>
import { onMounted, ref } from 'vue'
import { api, node } from '../api'
import { formatDate, useAction } from '../util'

const props = defineProps({ path: { type: String, required: true } })
const revisions = ref(null) // newest first

const { error, run: load } = useAction(async () => {
  revisions.value = await api.get(node(props.path, '?history'))
})
onMounted(load)
</script>

<template>
  <main class="doc">
    <p v-if="error" class="alert" role="alert">{{ error }}</p>
    <template v-else-if="revisions">
      <div class="page-head"><h1>Page history</h1></div>
      <p class="muted">Every save is kept as a version. Open one to see what changed or to restore it.</p>
      <div class="scroll">
        <table>
          <thead><tr><th>Version</th><th>Title</th><th>Saved by</th><th>Date</th></tr></thead>
          <tbody>
            <tr v-for="(r, i) in revisions" :key="r.version">
              <td>
                <RouterLink :to="`${path}?version=${r.version}`">Version {{ r.version }}</RouterLink>
                <span v-if="i === 0" class="muted"> (current)</span>
              </td>
              <td>{{ r.title }}</td>
              <td><RouterLink :to="`/users/${r.author.username}`">{{ r.author.displayName }}</RouterLink></td>
              <td>{{ formatDate(r.createdAt) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </main>
</template>
