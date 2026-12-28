import { ref } from 'vue'

// The confirmation banner. It lives outside the screens, so a message shown
// just before or after a navigation stays visible.
export const flashMessage = ref(null)

const DURATION = 5000
let nextId = 0
let timer

export function flash(text) {
  flashMessage.value = { id: ++nextId, text }
  resumeFlash()
}

export function dismissFlash() {
  clearTimeout(timer)
  flashMessage.value = null
}

// Held while the pointer or keyboard focus is on the banner.
export const holdFlash = () => clearTimeout(timer)
export function resumeFlash() {
  clearTimeout(timer)
  timer = setTimeout(dismissFlash, DURATION)
}
