import { ref } from 'vue'
import { api } from './api'

// What a visitor may do before logging in: { signupEnabled, firstRun, googleLogin }.
export const config = ref({})

export async function loadConfig() {
  config.value = await api.get('/config')
}
