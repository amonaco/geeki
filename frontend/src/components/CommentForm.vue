<script setup>
import { ref } from 'vue'
import { useAction } from '../util'

// Writes a new comment, or edits one. save is given { content, kaizen }.
const props = defineProps({
  comment: { type: Object, default: null },
  save: { type: Function, required: true },
})
defineEmits(['cancel'])
const empty = { content: '', kaizen: false }
const form = ref(props.comment ? { content: props.comment.content, kaizen: props.comment.kaizen } : { ...empty })

// Every kaizenment is work for the space admins, so ask before ticking it.
function warn(event) {
  if (!event.target.checked) return
  if (confirm("You're generating load on the admins. Only use this feature if you think you're making a substantial contribution.")) return
  form.value.kaizen = event.target.checked = false
}

const { busy, error, run: submit } = useAction(async () => {
  await props.save(form.value)
  form.value = { ...empty }
})
</script>

<template>
  <form class="stack" @submit.prevent="submit()">
    <p v-if="error" class="alert" role="alert">{{ error }}</p>
    <textarea v-model="form.content" rows="3" required maxlength="10000" :aria-label="comment ? 'Edit comment' : 'New comment'" placeholder="Write a comment. Markdown works here too."></textarea>
    <label class="check kaizen-check">
      <input v-model="form.kaizen" type="checkbox" @change="warn" />
      <span><strong>Make it a kaizenment</strong> <span class="muted">Something on this page needs to change. Space admins look at every one.</span></span>
    </label>
    <div class="actions">
      <button class="primary" :disabled="busy || !form.content.trim()">{{ comment ? 'Save' : 'Add' }} {{ form.kaizen ? 'kaizenment' : 'comment' }}</button>
      <button v-if="comment" type="button" @click="$emit('cancel')">Cancel</button>
    </div>
  </form>
</template>
