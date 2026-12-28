<script setup>
import { computed } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'

const props = defineProps({ source: { type: String, required: true } })
// Page content comes from other users: always sanitise before v-html. Styles and
// forms are dropped so a page cannot restyle the app or imitate its login.
const html = computed(() => DOMPurify.sanitize(marked.parse(props.source, { gfm: true }), {
  USE_PROFILES: { html: true },
  FORBID_TAGS: ['style', 'form', 'button', 'textarea', 'select'],
  FORBID_ATTR: ['style', 'class', 'id'],
}))
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div class="prose" v-html="html"></div>
</template>
