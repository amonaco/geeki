<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { config } from '../config' // loaded by the login and sign-up screens

// The sidebar for visitors who are not signed in. It must not show anything
// from the wiki itself, such as the names of spaces.
const route = useRoute()
const googleLink = computed(() => {
  const back = route.query.redirect
  return '/api/auth/google' + (typeof back === 'string' ? '?redirect=' + encodeURIComponent(back) : '')
})
</script>

<template>
  <aside class="welcome">
    <div class="brand"><img src="/favicon.svg" alt="" width="36" height="36" />Geeki</div>
    <p class="tagline">Your team's knowledge, organised like folders on your computer.</p>
    <a v-if="config.googleLogin && !config.firstRun" :href="googleLink" class="button google">
      <svg viewBox="0 0 48 48" width="18" height="18" aria-hidden="true">
        <path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z" />
        <path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z" />
        <path fill="#FBBC05" d="M10.53 28.59A14.5 14.5 0 0 1 9.77 24c0-1.6.27-3.14.76-4.59l-7.98-6.19A24 24 0 0 0 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z" />
        <path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z" />
      </svg>
      Continue with Google
    </a>
    <dl>
      <dt>Spaces</dt>
      <dd>One for each team, project or topic, plus a private one of your own.</dd>
      <dt>Pages inside pages</dt>
      <dd>Nest them as deep as you need. The path always shows where you are.</dd>
      <dt>The right people</dt>
      <dd>Choose who can read and who can edit, space by space.</dd>
      <dt>Nothing overwritten</dt>
      <dd>Every save is a version you can compare and restore.</dd>
    </dl>
  </aside>
</template>
