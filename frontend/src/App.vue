<script setup lang="ts">
import { useAuth } from '@/app/auth'
import AppShell from '@/layouts/AppShell.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

const auth = useAuth()
</script>

<template>
  <AppShell v-if="auth.state.ready" />
  <main v-else class="boot-screen">
    <div class="boot-plate" role="alert">
      <p class="eyebrow">SESSION CONTROL // ERROR</p>
      <h1>Не удалось открыть платформу</h1>
      <p>{{ auth.state.error || 'Проверяем защищённую сессию…' }}</p>
      <SignalButton label="Повторить вход" type="button" @click="auth.login" />
    </div>
  </main>
</template>
