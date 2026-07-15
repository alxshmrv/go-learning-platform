<script setup lang="ts">
import { RouterLink } from 'vue-router'

import gopherNotFound from '@/assets/brand/gopher-not-found.png'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
</script>

<template>
  <BevelPanel tone="light" class="not-found">
    <PanelHeader label="Ошибка навигации" icon="!" meta="404" />
    <div class="not-found__copy">
      <strong>Этот модуль не установлен</strong>
      <p>Адрес не относится к доступным поверхностям прототипа.</p>
      <RouterLink class="inline-action" to="/">
        Вернуться на главную <span aria-hidden="true">›</span>
      </RouterLink>
    </div>
    <img class="not-found__mascot" :src="gopherNotFound" alt="" aria-hidden="true" />
  </BevelPanel>
</template>
