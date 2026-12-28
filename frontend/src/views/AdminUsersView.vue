<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../api'
import { flash } from '../flash'
import { session } from '../session'
import { loadUsers, users } from '../users'
import { formatDate, useAction } from '../util'
import NewUserFields from '../components/NewUserFields.vue'
import UserAvatar from '../components/UserAvatar.vue'

const { error, busy, run } = useAction(async (fn, message) => {
  await fn?.()
  if (message) flash(message)
  await loadUsers()
})
onMounted(() => run())

function patch(user, body, message) {
  if (body.isActive === false && !confirm(`Deactivate ${user.displayName}? They will be logged out and unable to log in.`)) return
  run(() => api.patch(`/admin/users/${user.id}`, body), message)
}

const blank = () => ({ username: '', email: '', displayName: '', password: '', isAdmin: false })
const form = ref(null)
const { busy: creating, error: createError, run: create } = useAction(async () => {
  const user = await api.post('/admin/users', form.value)
  flash(`User "${user.displayName}" created`)
  form.value = null
  await run()
})
</script>

<template>
  <main class="page">
    <div class="page-head">
      <h1>Users</h1>
      <button v-if="!form" class="primary" @click="form = blank()">Create user</button>
    </div>
    <form v-if="form" class="stack card new-user" autocomplete="off" @submit.prevent="create()">
      <h2>New user</h2>
      <p v-if="createError" class="alert" role="alert">{{ createError }}</p>
      <NewUserFields v-model="form" />
      <label class="check"><input v-model="form.isAdmin" type="checkbox" /> Site administrator</label>
      <div class="actions">
        <button class="primary" :disabled="creating">Create user</button>
        <button type="button" @click="form = null">Cancel</button>
      </div>
    </form>
    <p v-if="error" class="alert" role="alert">{{ error }}</p>
    <div class="scroll">
      <table>
        <thead><tr><th>Name</th><th>Email</th><th>Joined</th><th>Kaizenments</th><th>Role</th><th>Status</th><th></th></tr></thead>
        <tbody>
          <tr v-for="u in users" :key="u.id" :class="{ off: !u.isActive }">
            <td><RouterLink :to="`/users/${u.username}`" class="person"><UserAvatar :user="u" /><span>{{ u.displayName }}<br /><span class="muted">{{ u.username }}</span></span></RouterLink></td>
            <td>{{ u.email }}</td>
            <td>{{ formatDate(u.createdAt) }}</td>
            <td>{{ u.kaizenments ? `${u.kaizepted} of ${u.kaizenments} kaizepted` : 'None' }}</td>
            <td>{{ u.isAdmin ? 'Administrator' : 'User' }}</td>
            <td>{{ u.isActive ? 'Active' : 'Deactivated' }}</td>
            <td class="right">
              <template v-if="u.id !== session.user?.id">
                <button class="link" :disabled="busy" @click="patch(u, { isAdmin: !u.isAdmin }, `${u.displayName} is ${u.isAdmin ? 'no longer' : 'now'} a site administrator`)">{{ u.isAdmin ? 'Remove admin' : 'Make admin' }}</button>
                <button class="link" :disabled="busy" @click="patch(u, { isActive: !u.isActive }, `${u.displayName} ${u.isActive ? 'deactivated' : 'reactivated'}`)">{{ u.isActive ? 'Deactivate' : 'Reactivate' }}</button>
              </template>
              <span v-else class="muted">You</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </main>
</template>
