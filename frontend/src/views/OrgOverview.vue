<script setup>
import SpaceList from '../components/SpaceList.vue'

defineProps({ org: { type: Object, required: true }, spaces: { type: Array, required: true } })
</script>

<template>
  <main class="doc">
    <div class="page-head">
      <h1>{{ org.name }}</h1>
      <div v-if="org.role === 'admin'" class="actions">
        <RouterLink :to="`${org.path}?action=settings`" class="button">Organization settings</RouterLink>
        <RouterLink :to="`${org.path}?action=new`" class="button primary">Create space</RouterLink>
      </div>
    </div>
    <p v-if="org.description" class="lead">{{ org.description }}</p>
    <h2>Spaces</h2>
    <SpaceList v-if="spaces.length" :spaces="spaces" />
    <p v-else class="empty">{{ org.role === 'admin' ? 'No spaces yet. Create one for a team, project or topic.' : 'No spaces have been shared with you here yet.' }}</p>
  </main>
</template>
