<script setup>
import { ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { session, signOut } from './session'
import FlashBanner from './components/FlashBanner.vue'
import PathBar from './components/PathBar.vue'
import SideBar from './components/SideBar.vue'
import UserAvatar from './components/UserAvatar.vue'
import WelcomeBar from './components/WelcomeBar.vue'

const route = useRoute()
const router = useRouter()
const fatal = ref('')
const mySpace = computed(() => `/~${session.user?.username}`)
// In the tree, remount only when its first step changes, other views on every path.
const viewKey = computed(() => route.params.key || route.path)

router.onError((e) => { fatal.value = e.message })

async function logout() {
  try {
    await router.push('/')
    if (route.path !== '/') return // the user chose to keep unsaved changes
    await signOut()
    await router.push('/login')
  } catch (e) {
    fatal.value = e.message
  }
}
</script>

<template>
  <header v-if="session.user" class="topbar">
    <RouterLink to="/" class="brand"><img src="/favicon.svg" alt="" width="26" height="26" />Geeki</RouterLink>
    <nav>
      <RouterLink to="/" exact-active-class="on" active-class="">Spaces</RouterLink>
      <RouterLink :to="mySpace" :class="{ on: `/${route.params.key}` === mySpace }">My space</RouterLink>
      <RouterLink v-if="session.user.isAdmin" to="/admin/users" active-class="on">Users</RouterLink>
    </nav>
    <div class="account">
      <RouterLink to="/profile" class="me" active-class="on" title="Your profile">
        <UserAvatar :user="session.user" /><span>{{ session.user.displayName }}</span>
      </RouterLink>
      <button class="link" @click="logout">Log out</button>
    </div>
  </header>
  <PathBar v-if="session.user" />
  <p v-if="fatal" class="alert fatal" role="alert">{{ fatal }} <a href="">Reload</a></p>
  <!-- Every screen has a sidebar. Until the first route is known, there is no screen. -->
  <div class="shell" :class="{ guest: !session.user }">
    <SideBar v-if="session.user" />
    <WelcomeBar v-else-if="route.matched.length" />
    <RouterView :key="viewKey" />
  </div>
  <FlashBanner />
</template>
