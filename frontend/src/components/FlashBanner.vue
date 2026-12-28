<script setup>
import { dismissFlash, flashMessage, holdFlash, resumeFlash } from '../flash'
</script>

<template>
  <!-- The live region is always present, so screen readers announce changes to it. -->
  <div class="flash-region" role="status">
    <Transition name="flash" mode="out-in">
      <div v-if="flashMessage" :key="flashMessage.id" class="flash"
        @mouseenter="holdFlash" @mouseleave="resumeFlash" @focusin="holdFlash" @focusout="resumeFlash">
        <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="m3 8.5 3.2 3.2L13 5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
        <span>{{ flashMessage.text }}</span>
        <button aria-label="Dismiss" @click="dismissFlash">&times;</button>
      </div>
    </Transition>
  </div>
</template>
