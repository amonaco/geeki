<script setup>
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { session } from '../session'
import { loadUsers, users } from '../users'
import ImportUsers from './ImportUsers.vue'
import UserPicker from './UserPicker.vue'

// The sidebar of the Users section. Accounts are for site administrators;
// everyone else can look people up.
const router = useRouter()
const count = (test) => users.value.filter(test).length
const stats = computed(() => users.value && [
  ['Active', count((u) => u.isActive)],
  ['Deactivated', count((u) => !u.isActive)],
  ['Administrators', count((u) => u.isAdmin)],
])
if (session.user.isAdmin) loadUsers().catch(() => {}) // the Users screen reports errors

const found = ref(null)
watch(found, (user) => {
  if (!user) return
  router.push(`/users/${user.username}`)
  found.value = null
})
</script>

<template>
  <div class="tree-head"><span>Users</span></div>
  <template v-if="session.user?.isAdmin">
    <div v-if="stats" class="stats">
      <p class="total"><strong>{{ users.length }}</strong> {{ users.length === 1 ? 'user' : 'users' }}</p>
      <dl>
        <div v-for="[label, n] in stats" :key="label"><dt>{{ label }}</dt><dd>{{ n }}</dd></div>
      </dl>
    </div>
    <ImportUsers />
  </template>
  <UserPicker v-else v-model="found" />
</template>
