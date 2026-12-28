<script setup>
import { ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { flash } from '../flash'
import { spacePath, useAction } from '../util'
import SpaceFields from '../components/SpaceFields.vue'

const router = useRouter()
const form = ref({ name: '', key: '', description: '', defaultRole: '' })
const keyEdited = ref(false)

// Suggest a key from the name until the user types their own.
watch(() => form.value.name, (name) => {
  if (keyEdited.value) return
  const words = name.normalize('NFD').toUpperCase().replace(/[^A-Z0-9 ]/g, '').split(/\s+/).filter(Boolean)
  const key = words.length > 1 ? words.map((w) => w[0]).join('') : (words[0] || '')
  form.value.key = key.replace(/^[0-9]+/, '').slice(0, 8)
})

const { busy, error, run: submit } = useAction(async () => {
  const space = await api.post('/spaces', form.value)
  await router.push(spacePath(space) + '?action=settings')
  flash(`Space "${space.name}" created`)
})
</script>

<template>
  <main class="page narrow">
    <h1>Create space</h1>
    <form class="stack" @submit.prevent="submit()">
      <p v-if="error" class="alert" role="alert">{{ error }}</p>
      <SpaceFields v-model="form">
        <label>Key
          <input v-model="form.key" class="mono upper" required minlength="2" maxlength="16" pattern="[A-Za-z][A-Za-z0-9]+" @input="keyEdited = true" />
          <small>Short code used in the address, such as /ops. It can't be changed later.</small>
        </label>
      </SpaceFields>
      <div class="actions">
        <button class="primary" :disabled="busy">Create space</button>
        <RouterLink to="/" class="button">Cancel</RouterLink>
      </div>
      <p class="muted">You can add people on the next screen.</p>
    </form>
  </main>
</template>
