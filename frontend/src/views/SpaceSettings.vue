<script setup>
import { computed, inject, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { flash } from '../flash'
import { session } from '../session'
import { loadSpaces, orgs } from '../spaces'
import { ROLES, spaceApi, useAction } from '../util'
import SpaceFields from '../components/SpaceFields.vue'
import MemberList from '../components/MemberList.vue'
import DeleteSpace from '../components/DeleteSpace.vue'

const space = inject('space')
const router = useRouter()
const base = spaceApi(space.value)
const { name, description, defaultRole, organization } = space.value
const form = ref({ name, description, defaultRole, organization: organization?.key ?? '' })

// Moving a space changes who can see it, so it is for site administrators.
const canMove = computed(() => session.user?.isAdmin && !space.value.owner && orgs.value?.length > 0)
onMounted(() => { if (session.user?.isAdmin) loadSpaces() })
const formOrg = computed(() => orgs.value?.find((o) => o.key === form.value.organization) ?? (canMove.value ? null : organization))

const { busy, error, run: save } = useAction(async () => {
  const saved = await api.patch(base, form.value)
  if (saved.path !== space.value.path) {
    await router.push(`${saved.path}?action=settings`)
    return flash(`Space "${saved.name}" moved to ${saved.organization?.name ?? 'the root'}`)
  }
  space.value = saved
  flash('Space settings saved')
})

// A change of members may have been about ourselves.
async function refresh() {
  try {
    space.value = await api.get(base)
  } catch (e) {
    if (e.status === 404) space.value = { ...space.value, role: '' }
  }
}
</script>

<template>
  <main class="doc">
    <p v-if="space.role !== 'admin'" class="alert">Only space admins can change these settings.</p>
    <template v-else>
      <h1>Space settings</h1>
      <section>
        <h2>Details and audience</h2>
        <form class="stack" @submit.prevent="save()">
          <p v-if="error" class="alert" role="alert">{{ error }}</p>
          <SpaceFields v-model="form" :org="formOrg">
            <label v-if="canMove">Organization
              <select v-model="form.organization">
                <option value="">None</option>
                <option v-for="o in orgs" :key="o.key" :value="o.key">{{ o.name }}</option>
              </select>
              <small>Moving a space changes who the audience below is. Old links to it keep working.</small>
            </label>
          </SpaceFields>
          <div class="actions">
            <button class="primary" :disabled="busy">Save changes</button>
          </div>
        </form>
      </section>
      <section>
        <h2>Members and permissions</h2>
        <p class="muted">
          Viewers can read. Editors can also create, edit and delete pages. Space admins can also change these settings.
          {{ space.owner ? 'You always have full access to your own space.' : `${space.organization ? `Admins of ${space.organization.name} and site` : 'Site'} administrators always have full access.` }}
        </p>
        <MemberList :url="`${base}/permissions`" :roles="ROLES" place="this space" :owner="space.owner" @changed="refresh" />
      </section>
      <DeleteSpace v-if="!space.owner" :space="space" />
    </template>
  </main>
</template>
