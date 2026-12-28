<script setup>
import { session } from '../session'
import { spaces, spacesError as error } from '../spaces' // loaded by the sidebar
import { ROLES, spacePath } from '../util'
</script>

<template>
  <main class="page">
    <div class="page-head">
      <h1>Welcome to Geeki</h1>
      <RouterLink v-if="session.user?.isAdmin" to="/spaces/new" class="button primary">Create space</RouterLink>
    </div>
    <p v-if="error" class="alert" role="alert">{{ error }}</p>
    <template v-if="spaces">
      <h2>Spaces</h2>
      <ul v-if="spaces.length" class="space-list">
        <li v-for="s in spaces" :key="s.id">
          <RouterLink :to="spacePath(s)" class="space-link">
            <span class="space-key">{{ s.key }}</span>
            <span class="grow"><strong>{{ s.name }}</strong><span class="muted clamp">{{ s.description }}</span></span>
            <span class="muted role">{{ ROLES[s.role] }}</span>
          </RouterLink>
          <RouterLink v-if="s.role === 'admin'" :to="`${spacePath(s)}?action=settings`" class="button" :aria-label="`Space settings for ${s.name}`">Space settings</RouterLink>
        </li>
      </ul>
      <p v-else-if="session.user?.isAdmin" class="empty">No spaces yet. Create one for a team, project or topic.</p>
      <p v-else class="empty">
        No spaces have been shared with you yet. You can start writing in <RouterLink :to="`/~${session.user?.username}`">your own space</RouterLink>.
      </p>
    </template>
  </main>
</template>
