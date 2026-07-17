<script setup lang="ts">
import gopherAdmin from '@/assets/brand/gopher-admin.png'
import { routeLocation } from '@/app/navigation'
import CommunityModerationPanel from '@/features/community/CommunityModerationPanel.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import SignalLink from '@/shared/ui/SignalLink.vue'
</script>

<template>
  <div class="content-page">
    <PageTitlePlate
      eyebrow="ADMIN CONSOLE // COMMUNITY"
      title="Модерация обсуждений"
      description="Скрытие, удаление и ограничения авторов для комментариев к урокам и заданиям."
      :mascot-src="gopherAdmin"
      mascot-placement="admin"
      tone="carbon"
    >
      <template #aside><span class="admin-badge">MODERATION</span></template>
    </PageTitlePlate>
    <CommunityModerationPanel />
    <SignalLink label="Вернуться в админ-панель" :to="routeLocation('admin')" />
  </div>
</template>
