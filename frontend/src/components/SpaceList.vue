<script setup>
import { ROLES } from '../util'

defineProps({ spaces: { type: Array, required: true } })
</script>

<template>
  <ul class="space-list">
    <li v-for="s in spaces" :key="s.id">
      <RouterLink :to="s.path" class="space-link">
        <span class="space-key">{{ s.key }}</span>
        <span class="grow"><strong>{{ s.name }}</strong><span class="muted clamp">{{ s.description }}</span></span>
        <span class="muted role">{{ ROLES[s.role] }}</span>
      </RouterLink>
      <RouterLink v-if="s.role === 'admin'" :to="`${s.path}?action=settings`" class="button" :aria-label="`Space settings for ${s.name}`">Space settings</RouterLink>
    </li>
  </ul>
</template>
