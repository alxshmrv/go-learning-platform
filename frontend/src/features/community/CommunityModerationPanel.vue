<script setup lang="ts">
import { computed } from 'vue'

import {
  communityErrorMessage,
  useAdminDeleteComment,
  useModerationComments,
  useSetCommentRestriction,
  useSetCommentVisibility,
} from './api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

const comments = useModerationComments()
const visibility = useSetCommentVisibility()
const deletion = useAdminDeleteComment()
const restriction = useSetCommentRestriction()
const items = computed(() => comments.data.value?.pages.flatMap((page) => page.comments) || [])
const mutationPending = computed(() => visibility.isPending.value || deletion.isPending.value || restriction.isPending.value)
const errorMessage = computed(() => communityErrorMessage(
  visibility.error.value || deletion.error.value || restriction.error.value || comments.error.value,
  'Не удалось обновить модерацию.',
))
</script>

<template>
  <BevelPanel tone="light">
    <PanelHeader label="Очередь комментариев" icon="comments" :meta="`${items.length} loaded`" />
    <div v-if="comments.isPending.value" class="content-state" role="status">Загружаем комментарии…</div>
    <div v-else-if="comments.isError.value" class="content-state content-state--error" role="alert">
      <p>{{ errorMessage }}</p><SignalButton label="Повторить" kind="utility" @click="comments.refetch()" />
    </div>
    <p v-else-if="items.length === 0" class="comments-state">Комментариев пока нет.</p>
    <ol v-else class="moderation-list">
      <li v-for="comment in items" :key="comment.id" :data-state="comment.state">
        <header>
          <div><strong>{{ comment.authorName }}</strong><code>{{ comment.authorSub }}</code></div>
          <span>{{ comment.targetType }} / {{ comment.targetId }}</span>
        </header>
        <p v-if="comment.state === 'deleted'" class="comment-card__tombstone">Комментарий удалён, текст уничтожен.</p>
        <p v-else>{{ comment.body }}</p>
        <footer>
          <button v-if="comment.state !== 'deleted'" type="button" :disabled="mutationPending" @click="visibility.mutate({ commentId: comment.id, hidden: comment.state !== 'hidden' })">
            {{ comment.state === 'hidden' ? 'Вернуть' : 'Скрыть' }}
          </button>
          <button v-if="comment.state !== 'deleted'" type="button" :disabled="mutationPending" @click="deletion.mutate(comment.id)">Удалить</button>
          <button type="button" :disabled="mutationPending" @click="restriction.mutate({ userSub: comment.authorSub, restricted: !comment.authorRestricted })">
            {{ comment.authorRestricted ? 'Снять ограничение' : 'Ограничить автора' }}
          </button>
        </footer>
      </li>
    </ol>
    <div v-if="visibility.isError.value || deletion.isError.value || restriction.isError.value" class="comments-state comments-state--error" role="alert">{{ errorMessage }}</div>
    <SignalButton v-if="comments.hasNextPage.value" label="Показать ещё" kind="utility" :disabled="comments.isFetchingNextPage.value" @click="comments.fetchNextPage()" />
  </BevelPanel>
</template>
