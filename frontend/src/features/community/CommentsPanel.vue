<script setup lang="ts">
import { computed, ref } from 'vue'

import {
  communityErrorMessage,
  type CommentTargetType,
  useComments,
  useCreateComment,
  useDeleteComment,
} from './api'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

const props = defineProps<{ targetType: CommentTargetType; targetId: string; compact?: boolean }>()
const comments = useComments(props.targetType, props.targetId)
const createComment = useCreateComment(props.targetType, props.targetId)
const deleteComment = useDeleteComment(props.targetType, props.targetId)
const body = ref('')
const replyTo = ref('')
const replyBody = ref('')
const bodyLength = computed(() => Array.from(body.value).length)
const replyBodyLength = computed(() => Array.from(replyBody.value).length)
const threads = computed(() => comments.data.value?.pages.flatMap((page) => page.comments) || [])
const discussionLabel = computed(() => {
  if (props.targetType === 'project') return 'Обсуждение проекта'
  return props.compact ? 'Обсуждение задания' : 'Обсуждение урока'
})
const errorMessage = computed(() =>
  communityErrorMessage(
    createComment.error.value || deleteComment.error.value || comments.error.value,
    'Не удалось обновить обсуждение.',
  ),
)

function submitRoot() {
  const value = body.value
  if (!value.trim()) return
  createComment.mutate(
    { body: value },
    { onSuccess: () => (body.value = '') },
  )
}

function submitReply(parentCommentId: string) {
  const value = replyBody.value
  if (!value.trim()) return
  createComment.mutate(
    { body: value, parentCommentId },
    { onSuccess: () => { replyBody.value = ''; replyTo.value = '' } },
  )
}
</script>

<template>
  <section class="comments-panel" :class="{ 'comments-panel--compact': compact }" :aria-label="discussionLabel">
    <PanelHeader :label="discussionLabel" icon="comments" />

    <form class="comment-form" @submit.prevent="submitRoot">
      <label :for="`comment-${targetType}-${targetId}`">Новый комментарий</label>
      <textarea
        :id="`comment-${targetType}-${targetId}`"
        v-model="body"
        rows="compact ? 2 : 3"
        placeholder="Напишите по теме материала"
      ></textarea>
      <div class="comment-form__actions">
        <small>{{ bodyLength }}/2000</small>
        <SignalButton
          type="submit"
          :label="createComment.isPending.value ? 'Отправляем…' : 'Отправить'"
          :disabled="!body.trim() || bodyLength > 2000 || createComment.isPending.value"
        />
      </div>
    </form>

    <div v-if="comments.isPending.value" class="comments-state" role="status">Загружаем обсуждение…</div>
    <div v-else-if="comments.isError.value" class="comments-state comments-state--error" role="alert">
      <p>{{ errorMessage }}</p>
      <SignalButton label="Повторить" kind="utility" @click="comments.refetch()" />
    </div>
    <p v-else-if="threads.length === 0" class="comments-state">Комментариев пока нет. Начните обсуждение.</p>

    <ol v-else class="comment-threads">
      <li v-for="thread in threads" :key="thread.id" class="comment-thread">
        <article class="comment-card" :data-state="thread.state">
          <header><strong>{{ thread.authorName }}</strong><time :datetime="thread.createdAt">{{ new Date(thread.createdAt).toLocaleString('ru-RU') }}</time></header>
          <p v-if="thread.state === 'deleted'" class="comment-card__tombstone">Комментарий удалён.</p>
          <p v-else-if="thread.state === 'hidden'" class="comment-card__tombstone">Комментарий скрыт модератором.</p>
          <p v-else>{{ thread.body }}</p>
          <footer v-if="thread.state !== 'deleted'">
            <button v-if="thread.state === 'visible'" type="button" @click="replyTo = replyTo === thread.id ? '' : thread.id">Ответить</button>
            <button v-if="thread.own" type="button" :disabled="deleteComment.isPending.value" @click="deleteComment.mutate(thread.id)">Удалить</button>
          </footer>
        </article>

        <form v-if="replyTo === thread.id" class="comment-form comment-form--reply" @submit.prevent="submitReply(thread.id)">
          <label :for="`reply-${thread.id}`">Ответ для {{ thread.authorName }}</label>
          <textarea :id="`reply-${thread.id}`" v-model="replyBody" rows="2"></textarea>
          <div class="comment-form__actions">
            <button type="button" @click="replyTo = ''; replyBody = ''">Отмена</button>
            <SignalButton type="submit" label="Ответить" :disabled="!replyBody.trim() || replyBodyLength > 2000 || createComment.isPending.value" />
          </div>
        </form>

        <ol v-if="thread.replies?.length" class="comment-replies">
          <li v-for="reply in thread.replies" :key="reply.id">
            <article class="comment-card comment-card--reply" :data-state="reply.state">
              <header><strong>{{ reply.authorName }}</strong><time :datetime="reply.createdAt">{{ new Date(reply.createdAt).toLocaleString('ru-RU') }}</time></header>
              <p v-if="reply.state === 'deleted'" class="comment-card__tombstone">Ответ удалён.</p>
              <p v-else-if="reply.state === 'hidden'" class="comment-card__tombstone">Ответ скрыт модератором.</p>
              <p v-else>{{ reply.body }}</p>
              <footer v-if="reply.own && reply.state !== 'deleted'">
                <button type="button" :disabled="deleteComment.isPending.value" @click="deleteComment.mutate(reply.id)">Удалить</button>
              </footer>
            </article>
          </li>
        </ol>
      </li>
    </ol>

    <div v-if="createComment.isError.value || deleteComment.isError.value" class="comments-state comments-state--error" role="alert">{{ errorMessage }}</div>
    <SignalButton
      v-if="comments.hasNextPage.value"
      :label="comments.isFetchingNextPage.value ? 'Загружаем…' : 'Показать ещё'"
      kind="utility"
      :disabled="comments.isFetchingNextPage.value"
      @click="comments.fetchNextPage()"
    />
  </section>
</template>
