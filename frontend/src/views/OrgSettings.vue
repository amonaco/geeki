<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { flash } from '../flash'
import { session } from '../session'
import { ORG_ROLES, useAction } from '../util'
import MemberList from '../components/MemberList.vue'

const props = defineProps({ org: { type: Object, required: true }, spaces: { type: Array, required: true } })
const emit = defineEmits(['changed'])
const router = useRouter()
const base = `/organizations/${props.org.key}`
const form = ref({ name: props.org.name, description: props.org.description })

const { busy, error, run: save } = useAction(async () => {
  await api.patch(base, form.value)
  emit('changed')
  flash('Organization settings saved')
})

const { busy: deleting, error: deleteError, run: remove } = useAction(async () => {
  const { name } = props.org
  if (!confirm(`Delete the organization "${name}"? This can't be undone.`)) return
  await api.delete(base)
  await router.push('/')
  flash(`Organization "${name}" deleted`)
})
</script>

<template>
  <main class="doc">
    <h1>Organization settings</h1>
    <section>
      <h2>Details</h2>
      <form class="stack" @submit.prevent="save()">
        <p v-if="error" class="alert" role="alert">{{ error }}</p>
        <label>Name<input v-model="form.name" required maxlength="100" /></label>
        <label>Description<textarea v-model="form.description" rows="3" maxlength="1000"></textarea></label>
        <div class="actions"><button class="primary" :disabled="busy">Save changes</button></div>
      </form>
    </section>
    <section>
      <h2>Members</h2>
      <p class="muted">
        Members can open the spaces whose audience is everyone in {{ org.name }}. Organization admins manage every space here, and these settings.
        Site administrators always have full access.
      </p>
      <MemberList :url="`${base}/members`" :roles="ORG_ROLES" place="this organization" @changed="emit('changed')" />
    </section>
    <section v-if="session.user?.isAdmin" class="danger-zone">
      <h2>Delete organization</h2>
      <p class="muted">
        {{ spaces.length ? `Only an empty organization can be deleted. Move or delete its ${spaces.length === 1 ? 'space' : `${spaces.length} spaces`} first.`
          : 'This organization has no spaces, so it can be deleted. Its members keep their accounts.' }}
      </p>
      <p v-if="deleteError" class="alert" role="alert">{{ deleteError }}</p>
      <button class="danger" :disabled="deleting || spaces.length > 0" @click="remove()">Delete this organization</button>
    </section>
  </main>
</template>
