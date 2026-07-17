import type { ProjectFile } from './api'

export type ProjectTreeRow = {
  key: string
  name: string
  path: string
  depth: number
  kind: 'directory' | 'file'
  file?: ProjectFile
}

type ProjectTreeNode = {
  name: string
  path: string
  directories: Map<string, ProjectTreeNode>
  files: ProjectFile[]
}

export function projectTreeRows(files: ProjectFile[]): ProjectTreeRow[] {
  const root: ProjectTreeNode = {
    name: '',
    path: '',
    directories: new Map(),
    files: [],
  }

  for (const file of files) {
    const segments = file.path.split('/')
    let parent = root
    for (const segment of segments.slice(0, -1)) {
      const path = parent.path ? `${parent.path}/${segment}` : segment
      let directory = parent.directories.get(segment)
      if (!directory) {
        directory = { name: segment, path, directories: new Map(), files: [] }
        parent.directories.set(segment, directory)
      }
      parent = directory
    }
    parent.files.push(file)
  }

  const rows: ProjectTreeRow[] = []
  const visit = (parent: ProjectTreeNode, depth: number) => {
    const directories = [...parent.directories.values()]
      .sort((left, right) => left.name.localeCompare(right.name, 'ru'))
    for (const directory of directories) {
      rows.push({
        key: `directory:${directory.path}`,
        name: directory.name,
        path: directory.path,
        depth,
        kind: 'directory',
      })
      visit(directory, depth + 1)
    }
    for (const file of [...parent.files].sort((left, right) => left.path.localeCompare(right.path, 'ru'))) {
      rows.push({
        key: `file:${file.path}`,
        name: file.path.slice(file.path.lastIndexOf('/') + 1),
        path: file.path,
        depth,
        kind: 'file',
        file,
      })
    }
  }
  visit(root, 1)
  return rows
}
