<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { flash } from '../flash'
import { useAction } from '../util'
import KeyField from '../components/KeyField.vue'
import SpaceFields from '../components/SpaceFields.vue'

const props = defineProps({ org: { type: Object, default: null } }) // where to create it, if not at the root
const router = useRouter()
const form = ref({ name: '', key: '', description: '', defaultRole: '' })

const { busy, error, run: submit } = useAction(async () => {
  const space = await api.post(props.org ? `/organizations/${props.org.key}/spaces` : '/spaces', form.value)
  await router.push(space.path + '?action=settings')
  flash(`Space "${space.name}" created`)
})
</script>

<template>
  <main class="page narrow">
    <h1>Create space{{ org ? ` in ${org.name}` : '' }}</h1>
    <form class="stack" @submit.prevent="submit()">
      <p v-if="error" class="alert" role="alert">{{ error }}</p>
      <SpaceFields v-model="form" :org="org">
        <KeyField v-model="form" :example="`${org?.path ?? ''}/ops`" />
      </SpaceFields>
      <div class="actions">
        <button class="primary" :disabled="busy">Create space</button>
        <RouterLink :to="org?.path ?? '/'" class="button">Cancel</RouterLink>
      </div>
      <p class="muted">You can add people on the next screen.</p>
    </form>
  </main>
</template>
