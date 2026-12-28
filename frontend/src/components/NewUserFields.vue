<script setup>
const form = defineModel({ type: Object, required: true })
</script>

<template>
  <label>Full name<input v-model="form.displayName" required maxlength="80" autocomplete="name" /></label>
  <label>Username
    <input v-model="form.username" required minlength="2" maxlength="32" autocomplete="username" autocapitalize="none" spellcheck="false" />
    <small>Letters, digits, dots, dashes and underscores. Only a site administrator can change it later.</small>
  </label>
  <label>Email<input v-model="form.email" type="email" required autocomplete="email" /></label>
  <label>Password
    <input v-model="form.password" type="password" required minlength="8" autocomplete="new-password" />
    <small>At least 8 characters.</small>
  </label>
</template>
