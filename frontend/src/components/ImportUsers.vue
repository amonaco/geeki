<script setup>
import { ref } from 'vue'
import { api } from '../api'
import { flash } from '../flash'
import { loadUsers, newPasswords } from '../users'
import { useAction } from '../util'

const file = ref(null)
const input = ref(null)
const problems = ref([])
const SHOWN = 8

function choose(event) {
  file.value = event.target.files[0] ?? null
  error.value = ''
  problems.value = []
}
function reset() {
  file.value = null
  input.value.value = '' // so the same file can be chosen again once corrected
}

const { busy, error, run: upload } = useAction(async () => {
  problems.value = []
  try {
    const { created, passwords } = await api.upload('/admin/users/import', file.value)
    newPasswords.value = [...newPasswords.value, ...passwords]
    flash(`${created} ${created === 1 ? 'user' : 'users'} created`)
  } catch (e) {
    problems.value = e.data?.problems ?? []
    throw e
  } finally {
    reset()
  }
  await loadUsers()
})

function download(name, lines) {
  const url = URL.createObjectURL(new Blob([lines.join('\r\n') + '\r\n'], { type: 'text/csv' }))
  Object.assign(document.createElement('a'), { href: url, download: name }).click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
const template = () => download('geeki-users.csv', ['username,email,name,job title,password', 'jsmith,jsmith@example.com,Jo Smith,Analyst,'])
const savePasswords = () => download('geeki-passwords.csv', ['username,password', ...newPasswords.value.map((p) => `${p.username},${p.password}`)])
</script>

<template>
  <section class="import">
    <h2>Upload users</h2>
    <p class="muted">Create many accounts at once from a CSV file. Rows without a password get one.</p>
    <input id="users-csv" ref="input" type="file" accept=".csv,text/csv" class="file" :disabled="busy" @change="choose" />
    <label v-if="!file" for="users-csv" class="button">Choose CSV file</label>
    <template v-else>
      <p class="chosen">{{ file.name }}</p>
      <div class="actions">
        <button class="primary" :disabled="busy" @click="upload()">{{ busy ? 'Creating users' : 'Create users' }}</button>
        <button :disabled="busy" @click="reset()">Cancel</button>
      </div>
    </template>
    <button class="link" @click="template()">Download a template</button>

    <div v-if="error" class="alert" role="alert">
      {{ error }}
      <ul v-if="problems.length">
        <li v-for="(p, i) in problems.slice(0, SHOWN)" :key="i"><strong>Line {{ p.line }}:</strong> {{ p.message }}</li>
        <li v-if="problems.length > SHOWN">and {{ problems.length - SHOWN }} more</li>
      </ul>
    </div>
    <div v-if="newPasswords.length" class="new-passwords">
      <p>Geeki made {{ newPasswords.length === 1 ? 'a password' : 'passwords' }} for {{ newPasswords.length }} new {{ newPasswords.length === 1 ? 'user' : 'users' }}. Download now, as this can't be shown again.</p>
      <div class="actions">
        <button class="primary" @click="savePasswords()">Download passwords</button>
        <button @click="newPasswords = []">Done</button>
      </div>
    </div>
  </section>
</template>
