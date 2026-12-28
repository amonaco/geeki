<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import { flash } from '../flash'
import { useAction } from '../util'
import UserAvatar from './UserAvatar.vue'
import UserPicker from './UserPicker.vue'

// People and their roles, in a space or an organization. url is where the API
// keeps them, roles maps each role to its name, and place completes "added to".
const props = defineProps({
  url: { type: String, required: true },
  roles: { type: Object, required: true },
  place: { type: String, required: true },
  owner: { type: Object, default: null }, // always has access, so not listed
})
const emit = defineEmits(['changed']) // our own role may have changed too

const members = ref([])
const newUser = ref(null)
const newRole = ref(Object.keys(props.roles)[0])
const listed = computed(() => [...members.value.map((m) => m.user.id), props.owner?.id])

const { error, busy, run: change } = useAction(async (fn, message) => {
  try {
    await fn?.()
    if (message) flash(message)
  } finally {
    if (fn) emit('changed')
    members.value = await api.get(props.url)
  }
})
const grant = (user, role, message) => change(() => api.put(`${props.url}/${user.id}`, { role }), message)
const setRole = (user, role) => grant(user, role, `${user.displayName}'s role changed to "${props.roles[role]}"`)
const revoke = (user) => change(() => api.delete(`${props.url}/${user.id}`), `${user.displayName} removed from ${props.place}`)
async function add() {
  await grant(newUser.value, newRole.value, `${newUser.value.displayName} added to ${props.place}`)
  if (!error.value) newUser.value = null
}
onMounted(() => change())
</script>

<template>
  <p v-if="error" class="alert" role="alert">{{ error }}</p>
  <form class="add-person" @submit.prevent="add()">
    <UserPicker v-model="newUser" :exclude="listed" />
    <select v-model="newRole" aria-label="Role for the new member">
      <option v-for="(label, role) in roles" :key="role" :value="role">{{ label }}</option>
    </select>
    <button class="primary" :disabled="!newUser || busy">Add member</button>
  </form>
  <table v-if="members.length">
    <tbody>
      <tr v-for="m in members" :key="m.user.id">
        <td><RouterLink :to="`/users/${m.user.username}`" class="person"><UserAvatar :user="m.user" />{{ m.user.displayName }}</RouterLink></td>
        <td>
          <select :value="m.role" :disabled="busy" :aria-label="`Role for ${m.user.displayName}`" @change="setRole(m.user, $event.target.value)">
            <option v-for="(label, role) in roles" :key="role" :value="role">{{ label }}</option>
          </select>
        </td>
        <td class="right"><button class="link" :disabled="busy" @click="revoke(m.user)">Remove</button></td>
      </tr>
    </tbody>
  </table>
  <p v-else class="empty">No members have been added yet.</p>
</template>
