<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { flash } from '../flash'
import { session } from '../session'
import { useAction } from '../util'

const props = defineProps({ account: { type: Object, required: true } })
const emit = defineEmits(['saved'])
const router = useRouter()

const FIELDS = ['displayName', 'username', 'email', 'jobTitle', 'bio', 'isAdmin', 'isActive']
const pick = (user) => Object.fromEntries(FIELDS.map((f) => [f, user[f]]))
const form = ref(pick(props.account))
const isSelf = computed(() => props.account.id === session.user?.id)
const path = `/admin/users/${props.account.id}`

const { busy, error, run: save } = useAction(async () => {
  // Send only what changed, so the user's own edits meanwhile are not undone.
  const changes = Object.fromEntries(FIELDS.filter((f) => form.value[f] !== props.account[f]).map((f) => [f, form.value[f]]))
  if (changes.isActive === false && !confirm(`Deactivate ${props.account.displayName}? They will be logged out and unable to log in.`)) return
  const user = await api.patch(path, changes)
  const renamed = user.username !== props.account.username
  if (isSelf.value) session.user = user
  form.value = pick(user)
  emit('saved', user)
  if (renamed) await router.replace(`/users/${user.username}`)
  flash(`Changes to "${user.displayName}" saved`)
})

const password = ref('')
const { busy: pwBusy, error: pwError, run: savePassword } = useAction(async () => {
  await api.patch(path, { password: password.value })
  password.value = ''
  flash(`New password set for ${props.account.displayName}`)
})
</script>

<template>
  <form class="stack" autocomplete="off" @submit.prevent="save()">
    <h2>Edit user</h2>
    <p v-if="error" class="alert" role="alert">{{ error }}</p>
    <label>Full name<input v-model="form.displayName" required maxlength="80" autocomplete="off" /></label>
    <label>Username
      <input v-model="form.username" required minlength="2" maxlength="32" autocomplete="off" autocapitalize="none" spellcheck="false" />
      <small>Used to log in. Changing it also changes the address of their personal space, so old links to it stop working.</small>
    </label>
    <label>Email<input v-model="form.email" type="email" required autocomplete="off" /></label>
    <label>Job title<input v-model="form.jobTitle" maxlength="100" autocomplete="off" /></label>
    <label>About<textarea v-model="form.bio" rows="4" maxlength="2000"></textarea></label>
    <template v-if="!isSelf">
      <label class="check"><input v-model="form.isAdmin" type="checkbox" /> Site administrator</label>
      <label class="check"><input v-model="form.isActive" type="checkbox" /> Active, can log in</label>
    </template>
    <div class="actions"><button class="primary" :disabled="busy">Save changes</button></div>
  </form>
  <form v-if="!isSelf" class="stack" autocomplete="off" @submit.prevent="savePassword()">
    <h2>Password</h2>
    <p v-if="pwError" class="alert" role="alert">{{ pwError }}</p>
    <label>New password
      <input v-model="password" type="password" required minlength="8" autocomplete="new-password" />
      <small>At least 8 characters. They will be logged out everywhere and need this password to log in.</small>
    </label>
    <div class="actions"><button class="primary" :disabled="pwBusy">Set password</button></div>
  </form>
  <p v-else class="muted own-password">To change your password, go to <RouterLink to="/profile">your profile</RouterLink>.</p>
</template>
