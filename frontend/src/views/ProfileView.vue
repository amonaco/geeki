<script setup>
import { ref } from 'vue'
import { api } from '../api'
import { flash } from '../flash'
import { session } from '../session'
import { useAction } from '../util'
import UserAvatar from '../components/UserAvatar.vue'

const { displayName, email, jobTitle, bio } = session.user
const form = ref({ displayName, email, jobTitle, bio })
const { busy, error, run: save } = useAction(async () => {
  session.user = await api.patch('/me', form.value)
  flash('Profile saved')
})

const pw = ref({ currentPassword: '', newPassword: '' })
const { busy: pwBusy, error: pwError, run: savePassword } = useAction(async () => {
  await api.post('/me/password', pw.value)
  pw.value = { currentPassword: '', newPassword: '' }
  flash('Password changed')
})
</script>

<template>
  <main v-if="session.user" class="page narrow">
    <div class="profile-head">
      <UserAvatar :user="session.user" large />
      <div>
        <h1>{{ session.user.displayName }}</h1>
        <p class="muted">{{ session.user.username }}{{ session.user.isAdmin ? ', site administrator' : '' }}</p>
      </div>
    </div>
    <form class="stack" @submit.prevent="save()">
      <h2>Profile</h2>
      <p v-if="error" class="alert" role="alert">{{ error }}</p>
      <label>Full name<input v-model="form.displayName" required maxlength="80" autocomplete="name" /></label>
      <label>Email<input v-model="form.email" type="email" required autocomplete="email" />
        <small>Only you and site administrators can see this.</small></label>
      <label>Job title<input v-model="form.jobTitle" maxlength="100" autocomplete="organization-title" /></label>
      <label>About you<textarea v-model="form.bio" rows="4" maxlength="2000"></textarea></label>
      <div class="actions">
        <button class="primary" :disabled="busy">Save profile</button>
      </div>
    </form>
    <form class="stack" @submit.prevent="savePassword()">
      <h2>Password</h2>
      <p v-if="pwError" class="alert" role="alert">{{ pwError }}</p>
      <label>Current password<input v-model="pw.currentPassword" type="password" required autocomplete="current-password" /></label>
      <label>New password<input v-model="pw.newPassword" type="password" required minlength="8" autocomplete="new-password" />
        <small>At least 8 characters. Your other devices will be logged out.</small></label>
      <div class="actions">
        <button class="primary" :disabled="pwBusy">Change password</button>
      </div>
    </form>
  </main>
</template>
