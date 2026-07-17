import { describe, expect, it } from 'vitest'

import type { ProjectFile } from './api'
import { projectTreeRows } from './tree'

const file = (path: string): ProjectFile => ({
  path,
  size: 10,
  sha256: path,
  language: 'go',
  lineCount: 1,
  viewable: true,
  readme: false,
})

describe('projectTreeRows', () => {
  it('creates one deterministic directory row and keeps each file attached to its row', () => {
    const files = [file('cmd/api/main.go'), file('README.md'), file('cmd/worker/main.go')]

    const rows = projectTreeRows(files)

    expect(rows.map((row) => [row.kind, row.path, row.depth])).toEqual([
      ['directory', 'cmd', 1],
      ['directory', 'cmd/api', 2],
      ['file', 'cmd/api/main.go', 3],
      ['directory', 'cmd/worker', 2],
      ['file', 'cmd/worker/main.go', 3],
      ['file', 'README.md', 1],
    ])
    expect(rows.find((row) => row.path === 'cmd/api/main.go')?.file).toBe(files[0])
  })

  it('does not create synthetic parent rows for root files', () => {
    expect(projectTreeRows([file('go.mod')])).toEqual([
      expect.objectContaining({ kind: 'file', path: 'go.mod', depth: 1 }),
    ])
  })

  it('builds a maximum-file deep manifest without repeated full-tree scans', () => {
    const files = Array.from({ length: 1000 }, (_, index) =>
      file(`${String(index).padStart(4, '0')}/a/b/c/d/e/f/g/h/i/j/k/l/m/n/o/p/q/r/main.go`),
    )

    const rows = projectTreeRows(files)

    expect(rows).toHaveLength(20_000)
    expect(rows[0]).toEqual(expect.objectContaining({ kind: 'directory', path: '0000', depth: 1 }))
    expect(rows.at(-1)).toEqual(expect.objectContaining({ kind: 'file', path: '0999/a/b/c/d/e/f/g/h/i/j/k/l/m/n/o/p/q/r/main.go', depth: 20 }))
  })
})
