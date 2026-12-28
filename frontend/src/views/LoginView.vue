<script setup>
import { onMounted, reactive, ref, useTemplateRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { config, loadConfig } from '../config'
import { signIn } from '../session'
import { useAction } from '../util'
import CaptchaField from '../components/CaptchaField.vue'

const route = useRoute()
const router = useRouter()
const form = reactive({ login: '', password: '' })
const needsCaptcha = ref(false) // after a few wrong passwords
const captcha = ref({})
const sum = useTemplateRef('sum')

const { busy, error, run: submit } = useAction(async () => {
  try {
    await signIn('/auth/login', { ...form, captcha: captcha.value })
  } catch (e) {
    sum.value?.renew() // each sum works once
    if (e.data?.captchaRequired) needsCaptcha.value = true
    throw e
  }
  await router.push(typeof route.query.redirect === 'string' ? route.query.redirect : '/')
})

const GOOGLE_ERRORS = {
  google_no_account: 'There is no Geeki account for that Google account. Ask a Geeki administrator to add you with the same email address.',
  google_cancelled: 'Logging in with Google was cancelled.',
  google_failed: 'Logging in with Google did not work. Please try again.',
}
error.value = GOOGLE_ERRORS[route.query.error] ?? ''

onMounted(async () => {
  try {
    await loadConfig()
    if (config.value.firstRun) router.replace('/register')
  } catch (e) {
    error.value = e.message
  }
})
</script>

<template>
  <main class="auth">
    <form class="card" @submit.prevent="submit()">
      <h1>Log in</h1>
      <p v-if="error" class="alert" role="alert">{{ error }}</p>
      <label>Username or email<input v-model="form.login" required autofocus autocomplete="username" /></label>
      <label>Password<input v-model="form.password" type="password" required autocomplete="current-password" /></label>
      <CaptchaField v-if="needsCaptcha" ref="sum" v-model="captcha" />
      <button class="primary" :disabled="busy">Log in</button>
      <p v-if="config.signupEnabled" class="muted">New here? <RouterLink :to="{ path: '/register', query: route.query }">Create an account</RouterLink></p>
      <p v-else-if="config.signupEnabled === false" class="muted">Need an account? Ask a Geeki administrator.</p>
    </form>
  </main>
</template>
