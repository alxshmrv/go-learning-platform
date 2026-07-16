import type { Component } from 'vue'

export async function loadMonacoCodeEditor(): Promise<Component> {
  return (await import('./MonacoCodeEditor.vue')).default
}
