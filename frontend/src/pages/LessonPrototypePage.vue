<script setup lang="ts">
import { ref } from 'vue'

import gopherPractice from '@/assets/brand/gopher-practice.png'
import MonacoCodeEditor from '@/features/practice/MonacoCodeEditor.vue'
import BevelPanel from '@/shared/ui/BevelPanel.vue'
import GoWordmark from '@/shared/ui/GoWordmark.vue'
import PanelHeader from '@/shared/ui/PanelHeader.vue'
import SignalButton from '@/shared/ui/SignalButton.vue'

const source = ref(`package main

func main() {
	// Здесь появится первое учебное задание.
}
`)

const output = ref('Runner не подключён. Редактор работает локально и ничего не исполняет.')

function showRunnerBoundary() {
  output.value =
    'Запуск появится после подключения внутреннего coderunner adapter к Judge0. Код не отправлен.'
}
</script>

<template>
  <div class="lesson-page">
    <header class="lesson-header lesson-header--with-mascot">
      <div>
        <p class="breadcrumb">КУРС / ПРОТОТИП УРОКА / CODE LAB</p>
        <h1>Поверхность практики</h1>
        <p>Минимальный экран для проверки компоновки Monaco, задания и результата.</p>
      </div>
      <img class="page-mascot page-mascot--practice" :src="gopherPractice" alt="" aria-hidden="true" />
      <div class="lesson-version">
        <span>VERSION</span>
        <strong>PREVIEW</strong>
      </div>
    </header>

    <div class="lesson-layout">
      <div class="lesson-content">
        <BevelPanel tone="light">
          <PanelHeader label="Теоретический блок" icon="¶" meta="Placeholder" />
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
            <span class="prototype-badge">UI PROTOTYPE</span>
          </header>

          <div class="task-brief">
            <strong>Задача пока не опубликована</strong>
            <p>Редактор доступен для проверки интерфейса; выполнение кода намеренно отключено.</p>
          </div>

          <div class="editor-chassis">
            <div class="file-tabs" role="tablist" aria-label="Файлы задания">
              <button role="tab" aria-selected="true" type="button">main.go</button>
              <span class="editor-state"><i aria-hidden="true"></i>LOCAL BUFFER</span>
            </div>
            <MonacoCodeEditor v-model="source" />
            <div class="editor-toolbar">
              <span aria-label="Go 1.26, UTF-8"><GoWordmark decorative size="inline" /> 1.26 // UTF-8</span>
              <div>
                <SignalButton label="Format" kind="utility" disabled />
                <SignalButton label="Run" @click="showRunnerBoundary" />
              </div>
            </div>
          </div>

          <div class="output-console" aria-live="polite">
            <div class="output-console__title">
              <span>OUTPUT</span>
              <span>NO EXECUTION</span>
            </div>
            <pre>{{ output }}</pre>
          </div>
        </section>
      </div>

      <aside class="lesson-rail" aria-label="Навигация по уроку">
        <BevelPanel tone="carbon">
          <PanelHeader label="Структура" icon="≡" />
          <ol class="lesson-outline">
            <li class="is-current"><span>01</span>Теория</li>
            <li><span>02</span>Практика</li>
            <li><span>03</span>Продолжение</li>
          </ol>
        </BevelPanel>

        <BevelPanel tone="default" class="lesson-note">
          <span class="utility-tab">ВАЖНО</span>
          <strong>Без ложной интеграции</strong>
          <p>Frontend никогда не будет обращаться к Judge0 напрямую.</p>
        </BevelPanel>
      </aside>
    </div>
  </div>
</template>
