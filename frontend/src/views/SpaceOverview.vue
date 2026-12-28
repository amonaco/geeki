<script setup>
import { inject } from 'vue'
import { canEdit, spacePath } from '../util'
import PageList from '../components/PageList.vue'

const space = inject('space')
const pages = inject('pages')
</script>

<template>
  <main class="doc">
    <div class="page-head">
      <h1>{{ space.name }}</h1>
      <RouterLink v-if="space.role === 'admin'" :to="`${spacePath(space)}?action=settings`" class="button">Space settings</RouterLink>
    </div>
    <p v-if="space.description" class="lead">{{ space.description }}</p>
    <p v-if="space.owner" class="muted">
      Personal space of <RouterLink :to="`/users/${space.owner.username}`">{{ space.owner.displayName }}</RouterLink>
    </p>
    <template v-if="pages.length">
      <h2>Pages</h2>
      <PageList :pages="pages" />
    </template>
    <div v-else class="empty">
      <p>{{ canEdit(space) ? 'This space is empty. Add the first page to get started.' : 'Nothing has been written here yet.' }}</p>
      <RouterLink v-if="canEdit(space)" :to="`${spacePath(space)}?action=new`" class="button primary">Create page</RouterLink>
    </div>
  </main>
</template>
