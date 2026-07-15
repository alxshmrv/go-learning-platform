<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'

import gopherProfile from '@/assets/brand/gopher-profile.png'
import { useAuth } from '@/app/auth'
import {
  type UserProfile,
  useDeleteAvatar,
  useProfile,
  useUpdateProfile,
  useUploadAvatar,
} from '@/features/profile/api'
import { useAPI } from '@/shared/api/client'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

const auth = useAuth()
const api = useAPI()
const profile = useProfile()
const updateProfile = useUpdateProfile()
const uploadAvatar = useUploadAvatar()
const deleteAvatar = useDeleteAvatar()
const form = reactive({ displayName: '', autoExpandCSharp: false })
const serverSnapshot = ref<UserProfile>()
const formTouchedBeforeLoad = ref(false)
const syncingForm = ref(false)
const avatarURL = ref('')
const feedback = ref('')

const initials = computed(() => (form.displayName.trim().charAt(0) || 'G').toUpperCase())
const isDirty = computed(
  () =>
    (serverSnapshot.value === undefined && formTouchedBeforeLoad.value) ||
    (serverSnapshot.value !== undefined &&
      (form.displayName !== serverSnapshot.value.displayName ||
        form.autoExpandCSharp !== serverSnapshot.value.autoExpandCSharp)),
)
const busy = computed(
  () => updateProfile.isPending.value || uploadAvatar.isPending.value || deleteAvatar.isPending.value,
)

function releaseAvatarURL() {
  if (avatarURL.value) URL.revokeObjectURL(avatarURL.value)
  avatarURL.value = ''
}

async function loadAvatar() {
  releaseAvatarURL()
  if (!profile.data.value?.hasAvatar) return
  try {
    avatarURL.value = URL.createObjectURL(await api.blob('/api/v1/profile/avatar'))
  } catch {
    feedback.value = 'Аватар временно недоступен.'
  }
}

watch(
  form,
  () => {
    if (!syncingForm.value && serverSnapshot.value === undefined) formTouchedBeforeLoad.value = true
  },
  { deep: true, flush: 'sync' },
)

watch(
  () => profile.data.value,
  (value) => {
    if (!value) return
    const preserveDraft = isDirty.value
    serverSnapshot.value = value
    if (!preserveDraft) {
      syncingForm.value = true
      try {
        form.displayName = value.displayName
        form.autoExpandCSharp = value.autoExpandCSharp
        formTouchedBeforeLoad.value = false
      } finally {
        syncingForm.value = false
      }
    }
  },
  { immediate: true },
)

watch(
  () => profile.data.value?.hasAvatar,
  (hasAvatar, previous) => {
    if (!hasAvatar) {
      releaseAvatarURL()
      return
    }
    // The upload action reloads the blob itself so replacing an existing
    // avatar (true -> true) also works. This watcher only owns initial load.
    if (previous !== false) void loadAvatar()
  },
  { immediate: true },
)

async function save() {
  feedback.value = ''
  try {
    await updateProfile.mutateAsync({ ...form })
    feedback.value = 'Профиль сохранён.'
  } catch (error) {
    feedback.value = error instanceof Error ? error.message : 'Не удалось сохранить профиль.'
  }
}

async function chooseAvatar(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  feedback.value = ''
  try {
    await uploadAvatar.mutateAsync(file)
    await loadAvatar()
    feedback.value = 'Аватар сохранён.'
  } catch (error) {
    feedback.value = error instanceof Error ? error.message : 'Не удалось сохранить аватар.'
  }
}

async function removeAvatar() {
  feedback.value = ''
  try {
    await deleteAvatar.mutateAsync()
    releaseAvatarURL()
    feedback.value = 'Аватар удалён.'
  } catch (error) {
    feedback.value = error instanceof Error ? error.message : 'Не удалось удалить аватар.'
  }
}

onBeforeUnmount(releaseAvatarURL)
</script>

<template>
  <div class="content-page profile-layout">
    <BevelPanel tone="light">
      <PanelHeader label="Профиль" icon="●" :meta="profile.isPending.value ? 'Загрузка' : 'UserProfile'" />
      <div class="profile-card">
        <div class="avatar-slot">
          <img v-if="avatarURL" :src="avatarURL" alt="Аватар пользователя" />
          <span v-else aria-hidden="true">{{ initials }}</span>
        </div>
        <div>
          <p class="eyebrow">УЧЕБНЫЙ ПРОФИЛЬ</p>
          <h1>{{ form.displayName || 'Пользователь' }}</h1>
          <p>Профиль связан с неизменяемым идентификатором учётной записи.</p>
        </div>
        <img class="profile-mascot" :src="gopherProfile" alt="" aria-hidden="true" />
      </div>

      <form class="profile-form" @submit.prevent="save">
        <label>
          <span>ОТОБРАЖАЕМОЕ ИМЯ</span>
          <input v-model="form.displayName" type="text" minlength="1" maxlength="80" required />
        </label>
        <label class="switch-row">
          <span>
            <strong>Сравнения с C#</strong>
            <small>Автоматически раскрывать optional-блоки</small>
          </span>
          <input v-model="form.autoExpandCSharp" type="checkbox" />
        </label>

        <div class="avatar-controls">
          <label class="file-button">
            <span>Загрузить аватар</span>
            <input
              type="file"
              accept="image/png,image/jpeg,image/webp"
              :disabled="busy"
              @change="chooseAvatar"
            />
          </label>
          <button v-if="profile.data.value?.hasAvatar" type="button" :disabled="busy" @click="removeAvatar">
            Удалить
          </button>
          <small>PNG, JPEG или WebP, не более 2 МиБ.</small>
        </div>

        <p v-if="feedback" class="form-feedback" role="status">{{ feedback }}</p>
        <p v-if="profile.error.value" class="form-feedback form-feedback--error" role="alert">
          {{ profile.error.value.message }}
        </p>
        <SignalButton
          label="Сохранить профиль"
          kind="utility"
          type="submit"
          :disabled="busy || profile.isPending.value"
        />
      </form>
    </BevelPanel>

    <BevelPanel tone="carbon">
      <PanelHeader label="Доступ" icon="◆" />
      <dl class="access-list">
        <div><dt>ROLE</dt><dd>{{ auth.state.roles.join(' / ') }}</dd></div>
        <div><dt>AUTH</dt><dd>OIDC + PKCE</dd></div>
        <div><dt>SESSION</dt><dd>защищена</dd></div>
        <div><dt>SUBJECT</dt><dd class="subject-readout">{{ auth.state.subject }}</dd></div>
      </dl>
    </BevelPanel>
  </div>
</template>
