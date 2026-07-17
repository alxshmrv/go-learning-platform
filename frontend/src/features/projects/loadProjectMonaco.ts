import type { Component } from 'vue'

export async function loadProjectCodeViewer(): Promise<Component> {
  return (await import('./ProjectCodeViewer.vue')).default
}
