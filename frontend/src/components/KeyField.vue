<script setup>
import { ref, watch } from 'vue'

// The key of a new space or organization, suggested from form.name until the
// user types their own.
const form = defineModel({ type: Object, required: true })
defineProps({ example: { type: String, required: true } })
const edited = ref(false)

watch(() => form.value.name, (name) => {
  if (edited.value) return
  const words = name.normalize('NFD').toUpperCase().replace(/[^A-Z0-9 ]/g, '').split(/\s+/).filter(Boolean)
  const key = words.length > 1 ? words.map((w) => w[0]).join('') : (words[0] || '')
  form.value.key = key.replace(/^[0-9]+/, '').slice(0, 8)
})
</script>

<template>
  <label>Key
    <input v-model="form.key" class="mono upper" required minlength="2" maxlength="16" pattern="[A-Za-z][A-Za-z0-9]+" @input="edited = true" />
    <small>Short code used in the address, such as {{ example }}. It can't be changed later.</small>
  </label>
</template>
