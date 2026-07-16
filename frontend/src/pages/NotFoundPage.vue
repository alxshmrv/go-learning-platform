<script setup lang="ts">
import gopherNotFound from '@/assets/brand/gopher-not-found.png'
import { routeLocation } from '@/app/navigation'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'
</script>

<template>
  <BevelPanel tone="light" class="not-found">
    <PanelHeader label="Ошибка навигации" icon="error" meta="404" />
    <div class="not-found__copy">
      <strong>Этот модуль не установлен</strong>
      <p>Адрес не относится к доступным поверхностям прототипа.</p>
      <SignalLink label="Вернуться на главную" :to="routeLocation('dashboard')" />
    </div>
    <img class="not-found__mascot" :src="gopherNotFound" alt="" aria-hidden="true" />
  </BevelPanel>
</template>
