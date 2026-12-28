<script setup>
import { computed, inject, ref } from 'vue'
import { api } from '../api'
import { flash } from '../flash'
import { session } from '../session'
import { formatDate, useAction } from '../util'
import CommentForm from './CommentForm.vue'
import MarkdownBody from './MarkdownBody.vue'
import UserAvatar from './UserAvatar.vue'

const props = defineProps({
  comment: { type: Object, required: true },
  showPage: Boolean, // say which page it is on
})
const emit = defineEmits(['changed'])
const space = inject('space')
const editing = ref(false)
const url = `/comments/${props.comment.id}`
const noun = computed(() => (props.comment.kaizen ? 'kaizenment' : 'comment'))
const mine = computed(() => props.comment.author.id === session.user?.id)
const admin = computed(() => space.value.role === 'admin')

async function save(form) {
  await api.patch(url, form)
  editing.value = false
  flash(form.kaizen ? 'Kaizenment saved' : 'Comment saved')
  emit('changed')
}
const { busy, error, run: act } = useAction(async (fn, message) => {
  await fn()
  flash(message)
  emit('changed')
})
const kaizept = (kaizepted) => act(() => api.patch(url, { kaizepted }), kaizepted ? 'Kaizepted' : 'Kaizenment is pending again')
function remove() {
  if (confirm(`Delete this ${noun.value}? This can't be undone.`)) act(() => api.delete(url), props.comment.kaizen ? 'Kaizenment deleted' : 'Comment deleted')
}
</script>

<template>
  <li :id="`comment-${comment.id}`" class="comment">
    <UserAvatar :user="comment.author" />
    <div>
      <p v-if="showPage" class="on-page">On <RouterLink :to="`${comment.page.path}#comment-${comment.id}`">{{ comment.page.title }}</RouterLink></p>
      <header>
        <RouterLink :to="`/users/${comment.author.username}`">{{ comment.author.displayName }}</RouterLink>
        <span class="muted">{{ formatDate(comment.createdAt) }}{{ comment.updatedAt > comment.createdAt ? ', edited' : '' }}</span>
        <span v-if="comment.kaizepted"><span class="tag done">Kaizepted</span> <span class="muted">by {{ comment.kaizeptedBy.displayName }}</span></span>
        <span v-else-if="comment.kaizen" class="tag">Pending kaizenment</span>
      </header>
      <CommentForm v-if="editing" :comment="comment" :save="save" @cancel="editing = false" />
      <template v-else>
        <MarkdownBody :source="comment.content" />
        <p v-if="error" class="alert" role="alert">{{ error }}</p>
        <footer v-if="mine || admin">
          <template v-if="admin && comment.kaizen">
            <button v-if="comment.kaizepted" class="link" :disabled="busy" @click="kaizept(false)">Back to pending</button>
            <button v-else class="link" :disabled="busy" @click="kaizept(true)">Kaizept</button>
          </template>
          <button v-if="mine" class="link" :disabled="busy" @click="editing = true">Edit {{ noun }}</button>
          <button class="link danger" :disabled="busy" @click="remove()">Delete {{ noun }}</button>
        </footer>
      </template>
    </div>
  </li>
</template>
