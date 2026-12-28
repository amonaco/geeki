<script setup>
const form = defineModel({ type: Object, required: true })
</script>

<template>
  <label>Name<input v-model="form.name" required maxlength="100" /></label>
  <slot />
  <label>Description<textarea v-model="form.description" rows="3" maxlength="1000"></textarea></label>
  <label>Audience
    <select v-model="form.defaultRole">
      <option value="">Members only</option>
      <option value="viewer">Every Geeki user can view</option>
      <option value="editor">Every Geeki user can edit</option>
    </select>
    <small>Who can open this space without being added as a member.</small>
  </label>
</template>
