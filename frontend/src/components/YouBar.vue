<script setup>
import { useRoute } from 'vue-router'
import { session } from '../session'

// The sidebar of the You section: the user's own space and account.
const route = useRoute()
</script>

<template>
  <div class="tree-head"><span>You</span></div>
  <ul class="tree you">
    <li :class="{ on: route.meta.section !== 'you' }"><RouterLink :to="`/~${session.user?.username}`">Space</RouterLink></li>
    <li :class="{ on: route.meta.section === 'you' }"><RouterLink to="/profile">Account</RouterLink></li>
  </ul>
</template>
