<script setup>
import { onMounted, ref, useTemplateRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { config, loadConfig } from '../config'
import { flash } from '../flash'
import { signIn } from '../session'
import { useAction } from '../util'
import CaptchaField from '../components/CaptchaField.vue'
import NewUserFields from '../components/NewUserFields.vue'

const route = useRoute()
const router = useRouter()
const form = ref({ username: '', email: '', displayName: '', password: '' })
const captcha = ref({})
const sum = useTemplateRef('sum')

const { busy, error, run: submit } = useAction(async () => {
  try {
    await signIn('/auth/register', { ...form.value, captcha: captcha.value })
  } catch (e) {
    sum.value?.renew() // each sum works once
    throw e
  }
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
      <CaptchaField v-if="config.firstRun === false" ref="sum" v-model="captcha" />
      <button class="primary" :disabled="busy">Create account</button>
      <p v-if="!config.firstRun" class="muted">Already have an account? <RouterLink :to="{ path: '/login', query: route.query }">Log in</RouterLink></p>
    </form>
  </main>
</template>
