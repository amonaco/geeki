<script setup>
// A small sum to solve. The model is what the API expects: { id, answer }.
import { onMounted, ref } from 'vue'
import { api } from '../api'

const model = defineModel({ type: Object, required: true })
const question = ref('')
const error = ref('')

async function renew() {
  error.value = ''
  try {
    const next = await api.get('/auth/captcha')
    question.value = next.question
    model.value = { id: next.id, answer: '' }
  } catch (e) {
    error.value = e.message
  }
}

onMounted(renew)
defineExpose({ renew })
</script>

<template>
  <p v-if="error" class="alert" role="alert">{{ error }} <button type="button" class="link" @click="renew">Try again</button></p>
  <label v-else-if="question">What is {{ question }}?
    <input v-model="model.answer" required inputmode="numeric" pattern="\s*[0-9]+\s*" title="A number" autocomplete="off" />
  </label>
</template>
