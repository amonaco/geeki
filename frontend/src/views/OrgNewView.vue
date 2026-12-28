<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { flash } from '../flash'
import { useAction } from '../util'
import KeyField from '../components/KeyField.vue'

const router = useRouter()
const form = ref({ name: '', key: '', description: '' })

const { busy, error, run: submit } = useAction(async () => {
  const org = await api.post('/organizations', form.value)
  await router.push(org.path + '?action=settings')
  flash(`Organization "${org.name}" created`)
})
</script>

<template>
  <main class="page narrow">
    <h1>Create organization</h1>
    <p class="muted">An organization groups spaces, and has its own members and administrators.</p>
    <form class="stack" @submit.prevent="submit()">
      <p v-if="error" class="alert" role="alert">{{ error }}</p>
      <label>Name<input v-model="form.name" required maxlength="100" /></label>
      <KeyField v-model="form" example="/acme" />
      <label>Description<textarea v-model="form.description" rows="3" maxlength="1000"></textarea></label>
      <div class="actions">
        <button class="primary" :disabled="busy">Create organization</button>
        <RouterLink to="/" class="button">Cancel</RouterLink>
      </div>
      <p class="muted">You can add people on the next screen.</p>
    </form>
  </main>
</template>
