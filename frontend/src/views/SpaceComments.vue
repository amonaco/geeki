<script setup>
import { inject } from 'vue'
import CommentList from '../components/CommentList.vue'

const space = inject('space')
</script>

<template>
  <main class="doc">
    <h1>Comments</h1>
    <p class="lead">Everything people wrote on the pages of {{ space.name }}, newest first.</p>
    <CommentList :path="space.path" of-space />
  </main>
</template>
