<script setup>
import { computed, inject, onMounted, ref } from 'vue'
import { api } from '../api'
import { flash } from '../flash'
import { ROLES, useAction } from '../util'
import SpaceFields from '../components/SpaceFields.vue'
import UserAvatar from '../components/UserAvatar.vue'
import UserPicker from '../components/UserPicker.vue'
import DeleteSpace from '../components/DeleteSpace.vue'

const space = inject('space')
const base = `/spaces/${space.value.key}`
const { name, description, defaultRole } = space.value
const form = ref({ name, description, defaultRole })

const { busy, error, run: save } = useAction(async () => {
  space.value = await api.patch(base, form.value)
  flash('Space settings saved')
})

const perms = ref([])
const newUser = ref(null)
const newRole = ref('viewer')
const listed = computed(() => [...perms.value.map((p) => p.user.id), space.value.owner?.id])

const refresh = async () => {
  perms.value = await api.get(`${base}/permissions`)
  space.value = await api.get(base) // the change may have affected our own role
}
const { error: permError, busy: permBusy, run: change } = useAction(async (fn, message) => {
  try {
    await fn?.()
    if (message) flash(message)
  } finally {
    await refresh()
  }
})
const grant = (user, role, message) => change(() => api.put(`${base}/permissions/${user.id}`, { role }), message)
const setRole = (user, role) => grant(user, role, `${user.displayName}'s role changed to "${ROLES[role]}"`)
const revoke = (user) => change(() => api.delete(`${base}/permissions/${user.id}`), `${user.displayName} removed from this space`)
async function add() {
  await grant(newUser.value, newRole.value, `${newUser.value.displayName} added to this space`)
  if (!permError.value) newUser.value = null
}
onMounted(() => { if (space.value.role === 'admin') change() })
</script>

<template>
  <main class="doc">
    <p v-if="space.role !== 'admin'" class="alert">Only space admins can change these settings.</p>
    <template v-else>
      <h1>Space settings</h1>
      <section>
        <h2>Details and audience</h2>
        <form class="stack" @submit.prevent="save()">
          <p v-if="error" class="alert" role="alert">{{ error }}</p>
          <SpaceFields v-model="form" />
          <div class="actions">
            <button class="primary" :disabled="busy">Save changes</button>
          </div>
        </form>
      </section>
      <section>
        <h2>Members and permissions</h2>
        <p class="muted">
          Viewers can read. Editors can also create, edit and delete pages. Space admins can also change these settings.
          {{ space.owner ? 'You always have full access to your own space.' : 'Site administrators always have full access.' }}
        </p>
        <p v-if="permError" class="alert" role="alert">{{ permError }}</p>
        <form class="add-person" @submit.prevent="add()">
          <UserPicker v-model="newUser" :exclude="listed" />
          <select v-model="newRole" aria-label="Role for the new member">
            <option v-for="(label, role) in ROLES" :key="role" :value="role">{{ label }}</option>
          </select>
          <button class="primary" :disabled="!newUser || permBusy">Add member</button>
        </form>
        <table v-if="perms.length">
          <tbody>
            <tr v-for="p in perms" :key="p.user.id">
              <td><RouterLink :to="`/users/${p.user.username}`" class="person"><UserAvatar :user="p.user" />{{ p.user.displayName }}</RouterLink></td>
              <td>
                <select :value="p.role" :disabled="permBusy" :aria-label="`Role for ${p.user.displayName}`" @change="setRole(p.user, $event.target.value)">
                  <option v-for="(label, role) in ROLES" :key="role" :value="role">{{ label }}</option>
                </select>
              </td>
              <td class="right"><button class="link" :disabled="permBusy" @click="revoke(p.user)">Remove</button></td>
            </tr>
          </tbody>
        </table>
        <p v-else class="empty">No members have been added yet.</p>
      </section>
      <DeleteSpace v-if="!space.owner" :space="space" />
    </template>
  </main>
</template>
