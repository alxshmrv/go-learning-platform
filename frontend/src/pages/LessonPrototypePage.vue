<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'

import gopherPractice from '@/assets/brand/gopher-practice.png'
import MonacoCodeEditor from '@/features/practice/MonacoCodeEditor.vue'
import { practiceRunErrorMessage, useRunPracticeSpike } from '@/features/practice/api'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import GoWordmark from '@/shared/ui/GoWordmark.vue'
import PageTitlePlate from '@/shared/ui/PageTitlePlate.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'
import StatusLight from '@/shared/ui/StatusLight.vue'
import UtilityNotice from '@/shared/ui/UtilityNotice.vue'

const source = ref(`package main

import "fmt"

func main() {
	fmt.Println("Judge0 spike ready")
}
`)

const run = useRunPracticeSpike()
let currentRun: AbortController | undefined

const isRunning = computed(() => run.isPending.value)
const outputStatus = computed(() => {
  if (isRunning.value) return 'RUNNING'
  if (run.isError.value) return 'UNAVAILABLE'
  return run.data.value?.description.toUpperCase() || 'READY'
})
const output = computed(() => {
  if (isRunning.value) return 'Отправляем программу через защищённую backend-границу…'
  if (run.isError.value) return practiceRunErrorMessage(run.error.value)
  const result = run.data.value
  if (!result) return 'Готово к технической проверке одного короткого stdout-приложения.'
  return (
    result.stdout ||
    result.compileOutput ||
    result.stderr ||
    result.message ||
    '(Программа завершилась без вывода.)'
  )
})

async function runProgram() {
  currentRun = new AbortController()
  try {
    await run.mutateAsync({ source: source.value, stdin: '', signal: currentRun.signal })
  } catch {
    // The mutation owns the visible, sanitized error state.
  } finally {
    currentRun = undefined
  }
}

onBeforeUnmount(() => currentRun?.abort())
</script>

<template>
  <div class="lesson-page">
    <PageTitlePlate
      eyebrow="КУРС / ТЕХНИЧЕСКИЙ SPIKE / CODE LAB"
      title="Judge0 stdout spike"
      description="Ограниченная проверка внутреннего запуска короткой Go-программы через backend."
      :mascot-src="gopherPractice"
      mascot-placement="practice"
      tone="ice"
      density="compact"
    >
      <template #aside>
        <div class="lesson-version">
          <span>VERSION</span>
          <strong>RISK SPIKE</strong>
        </div>
      </template>
    </PageTitlePlate>

    <div class="lesson-layout">
      <div class="lesson-content">
        <BevelPanel tone="light">
          <PanelHeader label="Теоретический блок" icon="theory" meta="Placeholder" />
          <div class="lesson-placeholder">
            <span class="lesson-placeholder__index">01</span>
            <div>
              <h2>Здесь будет объяснение темы</h2>
              <p>
                В прототипе нет учебного текста. Блок показывает будущую плотность типографики,
                отступы и связь теории с inline-практикой.
              </p>
            </div>
          </div>
        </BevelPanel>

        <section class="practice-console" aria-labelledby="practice-title">
          <header class="practice-console__header">
            <div>
              <span class="practice-index">PRACTICE / 01</span>
              <h2 id="practice-title" aria-label="Минимальный Go workspace">
                Минимальный <GoWordmark decorative size="inline" /> workspace
              </h2>
            </div>
            <span class="prototype-badge">JUDGE0 SPIKE</span>
          </header>

          <div class="task-brief">
            <strong>Техническая проверка stdout</strong>
            <p>Это не учебное задание: код и результат не сохраняются, progress не изменяется.</p>
          </div>

          <div class="editor-chassis">
            <div class="file-tabs" role="tablist" aria-label="Файлы задания">
              <button role="tab" aria-selected="true" type="button">main.go</button>
              <span class="editor-state"><StatusLight />EPHEMERAL BUFFER</span>
            </div>
            <MonacoCodeEditor v-model="source" />
            <div class="editor-toolbar">
              <span aria-label="Judge0 CE, Go, UTF-8"><GoWordmark decorative size="inline" /> // JUDGE0 CE // UTF-8</span>
              <div>
                <SignalButton label="Format" kind="utility" disabled />
                <SignalButton :label="isRunning ? 'Running' : 'Run'" :disabled="isRunning" @click="runProgram" />
              </div>
            </div>
          </div>

          <div class="output-console" aria-live="polite">
            <div class="output-console__title">
              <span>OUTPUT</span>
              <span>{{ outputStatus }}</span>
            </div>
            <pre>{{ output }}</pre>
          </div>
        </section>
      </div>

      <aside class="lesson-rail" aria-label="Навигация по уроку">
        <BevelPanel tone="carbon">
          <PanelHeader label="Структура" icon="course" />
          <ol class="lesson-outline">
            <li class="is-current"><span>01</span>Теория</li>
            <li><span>02</span>Практика</li>
            <li><span>03</span>Продолжение</li>
          </ol>
        </BevelPanel>

        <UtilityNotice label="ВАЖНО" title="Без ложной интеграции">
          Frontend не обращается к Judge0 напрямую. Этот spike не сохраняет код и не завершает урок.
        </UtilityNotice>
      </aside>
    </div>
  </div>
</template>
