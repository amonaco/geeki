<script setup>
import { computed } from 'vue'
const props = defineProps({ user: { type: Object, required: true }, large: Boolean })
const initials = computed(() => {
  const words = props.user.displayName.trim().split(/\s+/)
  return [words[0], words.length > 1 ? words.at(-1) : ''].map((w) => [...w][0] || '').join('').toUpperCase()
})
</script>

<template>
  <span class="avatar" :class="{ large, ['tone' + (user.id % 5)]: true }" aria-hidden="true">{{ initials }}</span>
</template>
