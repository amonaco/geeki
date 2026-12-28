<script setup>
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { config, loadConfig } from '../config'
import { flash } from '../flash'
import { signIn } from '../session'
import { useAction } from '../util'
import NewUserFields from '../components/NewUserFields.vue'

const route = useRoute()
const router = useRouter()
const form = ref({ username: '', email: '', displayName: '', password: '' })

const { busy, error, run: submit } = useAction(async () => {
  await signIn('/auth/register', form.value)
  flash('Your account has been created')
  await router.push(typeof route.query.redirect === 'string' ? route.query.redirect : '/')
})

onMounted(async () => {
  try {
    await loadConfig()
    if (!config.value.signupEnabled) router.replace('/login')
  } catch (e) {
    error.value = e.message
  }
})
</script>

<template>
  <main class="auth">
    <form class="card" @submit.prevent="submit()">
      <h1>{{ config.firstRun ? 'Set up Geeki' : 'Create your account' }}</h1>
      <p v-if="config.firstRun" class="muted">This is the first account, so it will be the site administrator.</p>
      <p v-if="error" class="alert" role="alert">{{ error }}</p>
      <NewUserFields v-model="form" />
      <button class="primary" :disabled="busy">Create account</button>
      <p v-if="!config.firstRun" class="muted">Already have an account? <RouterLink :to="{ path: '/login', query: route.query }">Log in</RouterLink></p>
    </form>
  </main>
</template>
