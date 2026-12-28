<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../api'
import { session } from '../session'
import { loadUsers } from '../users'
import { useAction } from '../util'
import EditUser from '../components/EditUser.vue'
import UserAvatar from '../components/UserAvatar.vue'

const props = defineProps({ username: { type: String, required: true } })
const user = ref(null)
const account = ref(null) // full details, for site administrators
const { error, run: load } = useAction(async () => {
  user.value = await api.get('/users/' + encodeURIComponent(props.username))
  if (session.user?.isAdmin) account.value = await api.get(`/admin/users/${user.value.id}`)
})
onMounted(load)

function saved(changed) {
  account.value = user.value = changed
  loadUsers().catch(() => {}) // the sidebar counts administrators and active users
}
</script>

<template>
  <main class="page narrow">
    <p v-if="error" class="alert" role="alert">{{ error === 'Not found' && !user ? `There is no user "${username}".` : error }}</p>
    <template v-if="user">
      <div class="profile-head">
        <UserAvatar :user="user" large />
        <div>
          <h1>{{ user.displayName }}</h1>
          <p class="muted">{{ user.username }}{{ user.jobTitle ? `, ${user.jobTitle}` : '' }}</p>
          <p v-if="user.kaizenments" class="muted">Kaizenments: {{ user.kaizenments }}, of which {{ user.kaizepted }} kaizepted</p>
        </div>
      </div>
      <EditUser v-if="account" :account="account" @saved="saved" />
      <template v-else>
        <p v-if="user.bio" class="bio">{{ user.bio }}</p>
        <RouterLink v-if="user.id === session.user?.id" to="/profile" class="button">Edit profile</RouterLink>
      </template>
    </template>
  </main>
</template>
