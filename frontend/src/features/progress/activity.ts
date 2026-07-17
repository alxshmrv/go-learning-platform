import { onBeforeUnmount, onMounted } from 'vue'

import type { ChromeIconName } from '@/shared/ui/chrome-icons'

import {
  browserTimezoneOffsetMinutes,
  type ProgressAchievementCode,
  useRecordActivity,
} from './api'

export const activityHeartbeatIntervalMs = 30_000
export const recentInteractionWindowMs = 90_000
const MaxHeartbeatSeconds = 60

export function sampledActiveSeconds(
  now: number,
  lastSample: number,
  lastInteraction: number,
  visible: boolean,
) {
  if (!visible || now - lastInteraction > recentInteractionWindowMs) return 0
  return Math.max(0, Math.min(MaxHeartbeatSeconds, Math.floor((now - lastSample) / 1000)))
}

export function useLearningActivityHeartbeat() {
  const heartbeat = useRecordActivity()
  let timer: number | undefined
  let lastInteraction = 0
  let lastSample = 0
  let bufferedActiveSeconds = 0

  const visible = () => document.visibilityState === 'visible'
  const now = () => performance.now()
  const flush = (anchorWhenEmpty = false) => {
    if (heartbeat.isPending.value) return
    const activeSeconds = Math.min(MaxHeartbeatSeconds, bufferedActiveSeconds)
    if (activeSeconds === 0 && !anchorWhenEmpty) return
    bufferedActiveSeconds -= activeSeconds
    heartbeat.mutate({
      activeSeconds,
      timezoneOffsetMinutes: browserTimezoneOffsetMinutes(),
    }, {
      onError: () => {
        bufferedActiveSeconds = Math.min(
          MaxHeartbeatSeconds,
          bufferedActiveSeconds + activeSeconds,
        )
      },
    })
  }
  const accumulate = (current: number, wasVisible = visible()) => {
    bufferedActiveSeconds = Math.min(
      MaxHeartbeatSeconds,
      bufferedActiveSeconds + sampledActiveSeconds(
        current,
        lastSample,
        lastInteraction,
        wasVisible,
      ),
    )
    lastSample = current
  }
  const markInteraction = () => {
    const current = now()
    if (current - lastInteraction > recentInteractionWindowMs) lastSample = current
    lastInteraction = current
  }
  const sample = () => {
    const current = now()
    accumulate(current)
    flush()
  }
  const handleVisibility = () => {
    const current = now()
    if (!visible()) {
      // The interval before visibilitychange was visible; retain its bounded tail.
      accumulate(current, true)
      flush()
      return
    }
    lastSample = current
    lastInteraction = current
    flush(true)
  }

  onMounted(() => {
    const current = now()
    lastInteraction = current
    lastSample = current
    document.addEventListener('pointerdown', markInteraction, { passive: true })
    document.addEventListener('keydown', markInteraction)
    document.addEventListener('visibilitychange', handleVisibility)
    window.addEventListener('scroll', markInteraction, { passive: true })
    if (visible()) flush(true)
    timer = window.setInterval(sample, activityHeartbeatIntervalMs)
  })

  onBeforeUnmount(() => {
    if (timer !== undefined) window.clearInterval(timer)
    document.removeEventListener('pointerdown', markInteraction)
    document.removeEventListener('keydown', markInteraction)
    document.removeEventListener('visibilitychange', handleVisibility)
    window.removeEventListener('scroll', markInteraction)
  })
}

export function formatActiveTime(totalSeconds: number) {
  if (totalSeconds <= 0) return '0 мин'
  if (totalSeconds < 60) return '<1 мин'
  const totalMinutes = Math.floor(totalSeconds / 60)
  const hours = Math.floor(totalMinutes / 60)
  const minutes = totalMinutes % 60
  if (hours === 0) return `${minutes} мин`
  return minutes === 0 ? `${hours} ч` : `${hours} ч ${minutes} мин`
}

export function activityLevel(activeSeconds: number) {
  if (activeSeconds <= 0) return 0
  if (activeSeconds < 15 * 60) return 1
  if (activeSeconds < 30 * 60) return 2
  return 3
}

export const achievementPresentation: Record<
  ProgressAchievementCode,
  { title: string; detail: string; icon: ChromeIconName }
> = {
  first_task: {
    title: 'Первая задача',
    detail: 'Завершить обязательное задание',
    icon: 'practice',
  },
  first_lesson: {
    title: 'Первый урок',
    detail: 'Подтвердить завершение урока',
    icon: 'course',
  },
  three_day_streak: {
    title: 'Три дня подряд',
    detail: 'Сохранить серию из трёх дней',
    icon: 'activity',
  },
  active_hour: {
    title: 'Час практики',
    detail: 'Набрать 60 минут активного обучения',
    icon: 'activity',
  },
}
