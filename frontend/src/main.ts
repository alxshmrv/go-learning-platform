import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createApp } from 'vue'

import App from './App.vue'
import { authKey, createAuthClient, installAuthGuard } from './app/auth'
import { apiKey, createAPIClient } from './shared/api/client'
import './styles.css'

const auth = createAuthClient()
await auth.initialize()
const { createPlatformRouter } = await import('./app/router')
const router = createPlatformRouter()
installAuthGuard(router, auth)
const queryClient = new QueryClient()

createApp(App)
  .provide(authKey, auth)
  .provide(apiKey, createAPIClient(auth.accessToken))
  .use(router)
  .use(VueQueryPlugin, { queryClient })
  .mount('#app')
