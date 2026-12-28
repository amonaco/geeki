<script setup>
import { session } from '../session'
import { orgs, rootSpaces, spaces, spacesError as error } from '../spaces' // loaded by the sidebar
import OrgList from '../components/OrgList.vue'
import SpaceList from '../components/SpaceList.vue'
</script>

<template>
  <main class="page">
    <div class="page-head">
      <h1>Welcome to Geeki</h1>
      <div v-if="session.user?.isAdmin" class="actions">
        <RouterLink to="/organizations/new" class="button">Create organization</RouterLink>
        <RouterLink to="/spaces/new" class="button primary">Create space</RouterLink>
      </div>
    </div>
    <p v-if="error" class="alert" role="alert">{{ error }}</p>
    <template v-if="spaces">
      <!-- Without organizations, the root holds all spaces and they are not mentioned. -->
      <template v-if="orgs.length">
        <h2>Organizations</h2>
        <OrgList :orgs="orgs" />
      </template>
      <template v-if="rootSpaces.length || !orgs.length">
        <h2>{{ orgs.length ? 'Other spaces' : 'Spaces' }}</h2>
        <SpaceList v-if="rootSpaces.length" :spaces="rootSpaces" />
        <p v-else-if="session.user?.isAdmin" class="empty">No spaces yet. Create one for a team, project or topic.</p>
        <p v-else class="empty">
          No spaces have been shared with you yet. You can start writing in <RouterLink :to="`/~${session.user?.username}`">your own space</RouterLink>.
        </p>
      </template>
    </template>
  </main>
</template>
