<script setup>
import { computed, inject, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { flash } from '../flash'
import { parentPath, spaceApi, useAction } from '../util'

const props = defineProps({ space: { type: Object, required: true } })
const router = useRouter()
const pages = inject('pages')
const reloadPages = inject('reloadPages')

const dialog = ref(null)
const typed = ref('')
// HTML shows runs of spaces as one, so compare the names the way they look.
const normalize = (s) => s.trim().replace(/\s+/g, ' ')
const matches = computed(() => normalize(typed.value) === normalize(props.space.name))

const { busy: opening, error: openError, run: open } = useAction(async () => {
  await reloadPages() // show an up-to-date page count
  error.value = ''
  dialog.value.showModal()
})

const { busy, error, run: remove } = useAction(async () => {
  if (!matches.value) return
  const { name, path } = props.space
  await api.delete(spaceApi(props.space))
  await router.push(parentPath(path) || '/')
  flash(`Space "${name}" deleted`)
})
</script>

<template>
  <section class="danger-zone">
    <h2>Delete space</h2>
    <p class="muted">Permanently deletes this space with all its pages and permissions, for everyone.</p>
    <p v-if="openError" class="alert" role="alert">{{ openError }}</p>
    <button class="danger" :disabled="opening" @click="open()">Delete this space</button>

    <dialog ref="dialog" @close="typed = ''" aria-labelledby="delete-space-title">
      <form class="stack" @submit.prevent="remove()">
        <h2 id="delete-space-title">Delete {{ space.name }}?</h2>
        <p>
          This deletes the space and
          <strong>{{ pages.length === 1 ? '1 page' : `${pages.length} pages` }}</strong>.
          It can't be undone.
        </p>
        <label>
          <span>To confirm, type <strong class="confirm-name">{{ space.name }}</strong></span>
          <input v-model="typed" autofocus autocomplete="off" autocapitalize="none" spellcheck="false" aria-label="Type the name of the space" />
        </label>
        <p v-if="error" class="alert" role="alert">{{ error }}</p>
        <div class="actions">
          <button class="danger-fill" :disabled="!matches || busy">Delete space</button>
          <button type="button" @click="dialog.close()">Cancel</button>
        </div>
      </form>
    </dialog>
  </section>
</template>
