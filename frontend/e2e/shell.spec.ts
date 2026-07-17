import AxeBuilder from '@axe-core/playwright'
import { expect, type Locator, type Page, test } from '@playwright/test'
import { execFile } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const screenshotStyle = fileURLToPath(new URL('./screenshot.css', import.meta.url))
const repoRoot = fileURLToPath(new URL('../..', import.meta.url))
const execFileAsync = promisify(execFile)
const frontendURL = 'http://localhost:13100'
const apiURL = 'http://127.0.0.1:15200'
const tokenURL = 'http://keycloak.localhost:18082/realms/platform/protocol/openid-connect/token'
const thirtyDaysSeconds = 30 * 24 * 60 * 60
const keycloakLogin = {
  username: 'Имя пользователя или E-mail',
  password: 'Пароль',
  rememberMe: 'Запомнить меня',
  submit: 'Вход',
} as const

function crc32(input: Buffer) {
  let crc = 0xffffffff
  for (const byte of input) {
    crc ^= byte
    for (let bit = 0; bit < 8; bit++) {
      crc = (crc >>> 1) ^ (0xedb88320 & -(crc & 1))
    }
  }
  return (crc ^ 0xffffffff) >>> 0
}

function storedZIP(entries: Array<{ path: string; content: string | Buffer }>) {
  const localParts: Buffer[] = []
  const centralParts: Buffer[] = []
  let offset = 0

  for (const entry of entries) {
    const name = Buffer.from(entry.path)
    const content = Buffer.isBuffer(entry.content) ? entry.content : Buffer.from(entry.content)
    const checksum = crc32(content)
    const local = Buffer.alloc(30)
    local.writeUInt32LE(0x04034b50, 0)
    local.writeUInt16LE(20, 4)
    local.writeUInt32LE(checksum, 14)
    local.writeUInt32LE(content.length, 18)
    local.writeUInt32LE(content.length, 22)
    local.writeUInt16LE(name.length, 26)
    localParts.push(local, name, content)

    const central = Buffer.alloc(46)
    central.writeUInt32LE(0x02014b50, 0)
    central.writeUInt16LE(20, 4)
    central.writeUInt16LE(20, 6)
    central.writeUInt32LE(checksum, 16)
    central.writeUInt32LE(content.length, 20)
    central.writeUInt32LE(content.length, 24)
    central.writeUInt16LE(name.length, 28)
    central.writeUInt32LE(offset, 42)
    centralParts.push(central, name)
    offset += local.length + name.length + content.length
  }

  const centralDirectory = Buffer.concat(centralParts)
  const end = Buffer.alloc(22)
  end.writeUInt32LE(0x06054b50, 0)
  end.writeUInt16LE(entries.length, 8)
  end.writeUInt16LE(entries.length, 10)
  end.writeUInt32LE(centralDirectory.length, 12)
  end.writeUInt32LE(offset, 16)
  return Buffer.concat([...localParts, centralDirectory, end])
}

test.beforeEach(async () => {
  await execFileAsync('./scripts/e2e-stack.sh', ['reset-content'], { cwd: repoRoot })
})

const student = {
  username: process.env.DEV_STUDENT_USERNAME ?? 'student',
  password: process.env.DEV_STUDENT_PASSWORD ?? 'local-student-password',
}
const admin = {
  username: process.env.DEV_ADMIN_USERNAME ?? 'admin',
  password: process.env.DEV_ADMIN_PASSWORD ?? 'local-admin-password',
}

async function login(page: Page, credentials = student) {
  await page.goto('/')
  await expect(page).toHaveURL(/\/realms\/platform\/protocol\/openid-connect\/auth/)
  await page.getByLabel(keycloakLogin.username, { exact: true }).fill(credentials.username)
  await page.getByLabel(keycloakLogin.password, { exact: true }).fill(credentials.password)
  await page.getByRole('button', { name: keycloakLogin.submit, exact: true }).click()
  await expect(page).toHaveURL(`${frontendURL}/`)
}

async function resetStudentProfile(page: Page) {
  await page.goto('/profile')
  const displayName = page.getByRole('textbox', { name: 'ОТОБРАЖАЕМОЕ ИМЯ' })
  const csharpPreference = page.getByRole('checkbox', { name: /Сравнения с C#/ })
  await displayName.fill('Student User')
  await csharpPreference.uncheck()
  await page.getByRole('button', { name: 'Сохранить профиль' }).click()
  await expect(page.getByText('Профиль сохранён.')).toBeVisible()

  const deleteAvatar = page.getByRole('button', { name: 'Удалить' })
  if (await deleteAvatar.isVisible()) {
    await deleteAvatar.click()
    await expect(page.getByText('Аватар удалён.')).toBeVisible()
  }
}

async function loginStudentAtBaseline(page: Page) {
  await login(page)
  await resetStudentProfile(page)
  await page.goto('/')
}

async function expectNoAccessibilityViolations(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'])
    .analyze()

  expect(results.violations, JSON.stringify(results.violations, null, 2)).toEqual([])
}

async function replaceMonacoSource(page: Page, scope: Locator, source: string) {
  const editor = scope.locator('.monaco-editor').first()
  await expect(editor).toBeVisible()
  await editor.click({ position: { x: 180, y: 70 } })
  // The project uses Playwright's Windows-flavoured Desktop Chrome profile,
  // which makes Monaco bind Select All to Control even on a macOS host.
  await page.keyboard.press('Control+A')
  await page.keyboard.insertText(source)
}

test('student authenticates through PKCE and sees the approved chrome surface', async ({ page }) => {
  await loginStudentAtBaseline(page)
  await expect(page.getByRole('heading', { name: 'Go Backend', exact: true })).toBeVisible()
  await expect(page.locator('.hero-gopher')).toBeVisible()
  await expect(page.locator('.masthead-gopher')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Админ' })).toHaveCount(0)
  await expect(page.locator('.activity-calendar li')).toHaveCount(42)
  await expect(page.locator('.activity-readouts')).toContainText('CURRENT STREAK')
  await expect(page.locator('.activity-readouts')).toContainText('1 дн.')
  await expectNoAccessibilityViolations(page)
  await expect(page).toHaveScreenshot('dashboard.png', {
    fullPage: true,
    animations: 'disabled',
    stylePath: screenshotStyle,
  })
})

test('PKCE keeps access tokens short and rotates a thirty-day refresh session', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL(/\/realms\/platform\/protocol\/openid-connect\/auth/)
  await page.getByLabel(keycloakLogin.username, { exact: true }).fill(student.username)
  await page.getByLabel(keycloakLogin.password, { exact: true }).fill(student.password)
  await page.getByLabel(keycloakLogin.rememberMe, { exact: true }).check()

  const initialResponsePromise = page.waitForResponse((response) =>
    response.url() === tokenURL && response.request().method() === 'POST',
  )
  await page.getByRole('button', { name: keycloakLogin.submit, exact: true }).click()
  const initialResponse = await initialResponsePromise
  const initial = await initialResponse.json() as {
    expires_in: number
    refresh_expires_in: number
    refresh_token: string
  }

  expect(initial.expires_in).toBe(300)
  expect(initial.refresh_expires_in).toBeGreaterThanOrEqual(thirtyDaysSeconds - 5)
  expect(initial.refresh_expires_in).toBeLessThanOrEqual(thirtyDaysSeconds + 120)

  const secondPage = await page.context().newPage()
  const secondResponsePromise = secondPage.waitForResponse((response) =>
    response.url() === tokenURL && response.request().method() === 'POST',
  )
  await secondPage.goto('/')
  const second = await (await secondResponsePromise).json() as { refresh_token: string }
  expect(second.refresh_token).not.toBe(initial.refresh_token)

  const refreshedResponse = await page.request.post(tokenURL, {
    form: {
      grant_type: 'refresh_token',
      client_id: 'platform-web',
      refresh_token: initial.refresh_token,
    },
  })
  expect(refreshedResponse.status()).toBe(200)
  const refreshed = await refreshedResponse.json() as {
    refresh_expires_in: number
    refresh_token: string
  }
  expect(refreshed.refresh_token).not.toBe(initial.refresh_token)
  expect(refreshed.refresh_expires_in).toBeGreaterThanOrEqual(thirtyDaysSeconds - 10)

  const secondRefreshedResponse = await page.request.post(tokenURL, {
    form: {
      grant_type: 'refresh_token',
      client_id: 'platform-web',
      refresh_token: second.refresh_token,
    },
  })
  expect(secondRefreshedResponse.status()).toBe(200)

  const replayResponse = await page.request.post(tokenURL, {
    form: {
      grant_type: 'refresh_token',
      client_id: 'platform-web',
      refresh_token: initial.refresh_token,
    },
  })
  expect(replayResponse.status()).toBe(400)
  await secondPage.close()
})

test('desktop shell fills a wide viewport with minimal outer gutters', async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 })
  await loginStudentAtBaseline(page)

  const shell = await page.locator('.site-frame').boundingBox()

  expect(shell).not.toBeNull()
  expect(shell?.x).toBe(32)
  expect(shell?.width).toBe(1856)
})

test('course and lazy Monaco practice surfaces run the Judge0 stdout spike', async ({ page }) => {
  await loginStudentAtBaseline(page)
  await page.goto('/course')
  await expect(page.getByRole('heading', { name: 'Go Backend', exact: true })).toBeVisible()
  await expect(page.locator('.page-mascot--course')).toBeVisible()
  await expect(page).toHaveScreenshot('course-progress.png', {
    fullPage: true,
    animations: 'disabled',
    stylePath: screenshotStyle,
  })

  await page.getByRole('link', { name: 'Go Backend — на главную' }).click()
  await expect(page).toHaveURL(`${frontendURL}/`)

  await page.goto('/practice/prototype')
  await expect(page.getByRole('heading', { name: 'Judge0 stdout spike' })).toBeVisible()
  await expect(page.locator('.page-mascot--practice')).toBeVisible()
  await expect(page.getByText('main.go')).toBeVisible()
  await expect(page.locator('.monaco-editor')).toBeVisible()
  await page.getByRole('button', { name: 'Run' }).click()
  await expect(page.locator('.output-console')).toContainText('ACCEPTED', { timeout: 20_000 })
  await expect(page.locator('.output-console pre')).toContainText('Judge0 spike ready')
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await expect(page).toHaveScreenshot('practice.png', {
    fullPage: true,
    animations: 'disabled',
    stylePath: screenshotStyle,
  })
})

test('inline practice persists tasks and version-safe lesson completion', async ({ page, browser }) => {
  test.setTimeout(180_000)
  let authorization = ''
  const protectedPayloads: string[] = []
  page.on('request', (request) => {
    const header = request.headers().authorization
    if (request.url().includes('/api/v1/') && header) authorization = header
  })
  page.on('response', (response) => {
    const url = response.url()
    if (!url.includes('/api/v1/practice/tasks/') && !url.includes('/api/v1/lessons/')) return
    void response
      .text()
      .then((body) => protectedPayloads.push(body))
      .catch(() => undefined)
  })

  await loginStudentAtBaseline(page)
  await page.goto('/course/lessons/first-go-file')
  await expect(page.getByRole('heading', { name: 'Напечатайте приветствие' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Реализуйте сложение' })).toBeVisible()
  await expect.poll(() => authorization).toMatch(/^Bearer /)
  const timezoneOffsetMinutes = await page.evaluate(() => -new Date().getTimezoneOffset())
  const activityHeaders = { Authorization: authorization }
  const activityAnchor = await page.context().request.post(
    `${apiURL}/api/v1/progress/activity/heartbeat`,
    { headers: activityHeaders, data: { activeSeconds: 0, timezoneOffsetMinutes } },
  )
  expect(activityAnchor.status(), await activityAnchor.text()).toBe(200)

  const stdoutTask = page.locator('.practice-task').filter({ hasText: 'Напечатайте приветствие' })
  await replaceMonacoSource(
    page,
    stdoutTask,
    `package main

import "fmt"

func main() {
	fmt.Println("hello, Go")
}
`,
  )
  const stdoutSaveState = stdoutTask.locator('[data-save-state]')
  await expect(stdoutSaveState).toHaveAttribute('data-save-state', 'dirty')
  await expect(stdoutSaveState).toHaveAttribute('data-save-state', 'saved')
  await page.reload()
  const stdoutAfterReload = page.locator('.practice-task').filter({ hasText: 'Напечатайте приветствие' })
  await expect(stdoutAfterReload.locator('.monaco-editor')).toBeVisible()
  await expect(stdoutAfterReload.locator('.view-lines')).toContainText('hello, Go')
  await stdoutAfterReload.getByRole('button', { name: 'Решение' }).click()
  await expect(stdoutAfterReload.getByText('Эталонное решение')).toBeVisible()
  await stdoutAfterReload.getByRole('button', { name: 'Test' }).click()
  await expect(stdoutAfterReload.locator('.output-console')).toContainText('Проверки пройдены.', {
    timeout: 20_000,
  })
  await expect(stdoutAfterReload.locator('.prototype-badge')).toHaveText('ВЫПОЛНЕНО')

  const goTestTask = page.locator('.practice-task').filter({ hasText: 'Реализуйте сложение' })
  await replaceMonacoSource(
    page,
    goTestTask,
    `package task

func Add(left, right int)int{return left+right}
`,
  )
  await goTestTask.getByRole('button', { name: 'Format' }).click()
  await expect(goTestTask.locator('.view-lines')).toContainText('func Add(left, right int) int')
  await goTestTask.getByRole('button', { name: 'Run' }).click()
  await expect(goTestTask.locator('.output-console')).toContainText('Accepted', { timeout: 20_000 })
  await expect(goTestTask).toContainText('Попытки: 0')
  await goTestTask.getByRole('button', { name: 'Test' }).click()
  await expect(goTestTask.locator('.output-console')).toContainText('Проверки пройдены.', {
    timeout: 20_000,
  })
  await expect(goTestTask.locator('.prototype-badge')).toHaveText('ВЫПОЛНЕНО')

  await replaceMonacoSource(
    page,
    goTestTask,
    `package task

func Add(left, right int) int { return 0 }
`,
  )
  await goTestTask.getByRole('button', { name: 'Test' }).click()
  await expect(goTestTask.locator('.output-console')).toContainText('Есть непройденные проверки.', {
    timeout: 20_000,
  })
  await expect(goTestTask.locator('.prototype-badge')).toHaveText('ВЫПОЛНЕНО')
  await expect(goTestTask).toContainText('Попытки: 2')

  const completeLesson = page.getByRole('button', { name: 'Завершить урок' })
  await expect(completeLesson).toBeEnabled()
  await completeLesson.click()
  await expect(page.getByText('УРОК ЗАВЕРШЁН')).toBeVisible()
  await expect(page.getByText(/Завершена версия 1/)).toBeVisible()

  const activityHeartbeat = await page.context().request.post(
    `${apiURL}/api/v1/progress/activity/heartbeat`,
    { headers: activityHeaders, data: { activeSeconds: 60, timezoneOffsetMinutes } },
  )
  const activityHeartbeatText = await activityHeartbeat.text()
  expect(activityHeartbeat.status(), activityHeartbeatText).toBe(200)
  expect(JSON.parse(activityHeartbeatText)).toMatchObject({
    activity: { currentStreakDays: 1, todayActive: true },
  })
  expect(JSON.parse(activityHeartbeatText).activity.totalActiveSeconds).toBeGreaterThan(0)

  await page.goto('/')
  await expect(page.getByText('КУРС ЗАВЕРШЁН')).toBeVisible()
  await expect(page.locator('.progress-console__readout')).toContainText('100%')
  await expect(page.getByText(/самостоятельно 1/)).toBeVisible()
  await expect(page.getByText(/после решения 1/)).toBeVisible()
  await expect(page.locator('.activity-calendar li')).toHaveCount(42)
  await expect(page.locator('.activity-readouts')).toContainText('1 дн.')
  await expect(
    page.locator('.activity-readouts > div').filter({ hasText: 'ACTIVE TIME' }).locator('dd'),
  ).not.toHaveText('0 мин')
  await expect(
    page.locator('.achievement-grid li').filter({ hasText: 'Первая задача' }),
  ).toHaveAttribute('data-unlocked', 'true')
  await expect(
    page.locator('.achievement-grid li').filter({ hasText: 'Первый урок' }),
  ).toHaveAttribute('data-unlocked', 'true')
  await expectNoAccessibilityViolations(page)

  const adminContext = await browser.newContext({ baseURL: frontendURL })
  const adminPage = await adminContext.newPage()
  let adminAuthorization = ''
  adminPage.on('request', (request) => {
    const header = request.headers().authorization
    if (request.url().includes('/api/v1/') && header) adminAuthorization = header
  })
  try {
    await login(adminPage, admin)
    await expect.poll(() => adminAuthorization).toMatch(/^Bearer /)
    const adminHeaders = { Authorization: adminAuthorization }
    const draftResponse = await adminContext.request.get(
      `${apiURL}/api/v1/admin/lessons/lesson-demo/draft`,
      { headers: adminHeaders },
    )
    const draftText = await draftResponse.text()
    expect(draftResponse.status(), draftText).toBe(200)
    const draft = JSON.parse(draftText) as { revision: number }

    const previewResponse = await adminContext.request.post(
      `${apiURL}/api/v1/admin/lessons/lesson-demo/preview`,
      { headers: adminHeaders, data: { expectedRevision: draft.revision } },
    )
    const previewText = await previewResponse.text()
    expect(previewResponse.status(), previewText).toBe(200)
    const preview = JSON.parse(previewText) as { revision: number }

    const publishResponse = await adminContext.request.post(
      `${apiURL}/api/v1/admin/lessons/lesson-demo/publish`,
      { headers: adminHeaders, data: { expectedRevision: preview.revision } },
    )
    const publishText = await publishResponse.text()
    expect(publishResponse.status(), publishText).toBe(201)
    expect(JSON.parse(publishText)).toMatchObject({
      publishedLesson: { lessonId: 'lesson-demo', versionNumber: 2 },
    })
  } finally {
    await adminContext.close()
  }

  await page.goto('/course/lessons/first-go-file')
  await expect(page.locator('.version-cartridge strong')).toHaveText('V2')
  await expect(page.getByText('УРОК ЗАВЕРШЁН')).toBeVisible()
  await expect(page.getByText(/Завершена версия 1/)).toBeVisible()
  await page.goto('/course')
  const completedLesson = page.locator('.course-module li').filter({ hasText: 'Первый Go-файл' })
  await expect(completedLesson).toHaveAttribute('data-status', 'completed')
  await expect(completedLesson).toContainText('VERSION 2')
  await expect(completedLesson).toContainText('COMPLETED V1')

  await expect.poll(() => authorization).toMatch(/^Bearer /)
  const stateResponse = await page.context().request.get(`${apiURL}/api/v1/practice/tasks/practice-demo-stdout`, {
    headers: { Authorization: authorization },
  })
  const stateText = await stateResponse.text()
  expect(stateResponse.status(), stateText).toBe(200)
  expect(JSON.parse(stateText)).toMatchObject({
    state: { completed: true, solutionViewed: true, attempts: 1 },
  })

  const progressResponse = await page.context().request.get(`${apiURL}/api/v1/progress?timezoneOffsetMinutes=${timezoneOffsetMinutes}`, {
    headers: { Authorization: authorization },
  })
  const progressText = await progressResponse.text()
  expect(progressResponse.status(), progressText).toBe(200)
  const progressPayload = JSON.parse(progressText) as {
    activity: { totalActiveSeconds: number; currentStreakDays: number; calendar: unknown[] }
    achievements: Array<{ code: string; unlocked: boolean }>
  }
  expect(progressPayload).toMatchObject({
    aggregate: { status: 'completed', progressPercent: 100 },
    sections: [{ modules: [{ lessons: [{
      id: 'lesson-demo', versionNumber: 2, status: 'completed', completedVersionNumber: 1,
    }] }] }],
    recommended: null,
  })
  expect(progressPayload.activity.totalActiveSeconds).toBeGreaterThan(0)
  expect(progressPayload.activity.currentStreakDays).toBe(1)
  expect(progressPayload.activity.calendar).toHaveLength(42)
  expect(progressPayload.achievements).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ code: 'first_task', unlocked: true }),
      expect.objectContaining({ code: 'first_lesson', unlocked: true }),
    ]),
  )

  await expect.poll(() => protectedPayloads.length).toBeGreaterThan(4)
  const payloads = protectedPayloads.join('\n')
  expect(payloads).not.toContain('add_hidden_test.go')
  expect(payloads).not.toContain('TestAdd')
  expect(payloads).not.toContain('Add(20, 22)')
})

test('Runner hardening enforces the pinned toolchain and sandbox limits', async ({ page }) => {
  test.setTimeout(180_000)
  let authorization = ''
  page.on('request', (request) => {
    const header = request.headers().authorization
    if (request.url().includes('/api/v1/') && header) authorization = header
  })
  await loginStudentAtBaseline(page)
  await expect.poll(() => authorization).toMatch(/^Bearer /)

  async function run(source: string) {
    const response = await page.context().request.post(`${apiURL}/api/v1/practice/spike/run`, {
      headers: { Authorization: authorization },
      data: { source, stdin: '' },
    })
    return { response, text: await response.text() }
  }

  const toolchain = await run(`package main
import ("fmt"; "runtime")
func main() { fmt.Print(runtime.Version()) }
`)
  expect(toolchain.response.status(), toolchain.text).toBe(200)
  expect(JSON.parse(toolchain.text)).toMatchObject({ status: 'accepted', stdout: 'go1.26.5' })

  const network = await run(`package main
import ("fmt"; "net"; "time")
func main() {
  connection, err := net.DialTimeout("tcp", "platform-postgres:5432", time.Second)
  if err == nil { connection.Close(); fmt.Print("network-open"); return }
  fmt.Print("network-blocked")
}
`)
  expect(network.response.status(), network.text).toBe(200)
  expect(JSON.parse(network.text)).toMatchObject({ status: 'accepted', stdout: 'network-blocked' })

  const isolation = await run(`package main
import ("fmt"; "os")
func main() {
  for _, key := range []string{"AUTHN_TOKEN", "POSTGRES_PASSWORD", "REDIS_PASSWORD", "SECRET_KEY_BASE"} {
    if _, exists := os.LookupEnv(key); exists { fmt.Print("secret-leaked:", key); return }
  }
  for _, path := range []string{"/api/environment", "/var/run/docker.sock"} {
    if _, err := os.Stat(path); err == nil { fmt.Print("host-path-leaked:", path); return }
  }
  fmt.Print("sandbox-isolated")
}
`)
  expect(isolation.response.status(), isolation.text).toBe(200)
  expect(JSON.parse(isolation.text)).toMatchObject({ status: 'accepted', stdout: 'sandbox-isolated' })

  const cpu = await run(`package main
func main() { for {} }
`)
  expect(cpu.response.status(), cpu.text).toBe(200)
  expect(JSON.parse(cpu.text)).toMatchObject({ status: 'time_limit' })

  const wall = await run(`package main
import "time"
func main() { time.Sleep(10 * time.Second) }
`)
  expect(wall.response.status(), wall.text).toBe(200)
  expect(JSON.parse(wall.text)).toMatchObject({ status: 'time_limit' })

  const memory = await run(`package main
import "fmt"
func main() {
  chunks := make([][]byte, 0, 512)
  for index := 0; index < 512; index++ {
    chunk := make([]byte, 1 << 20)
    for offset := range chunk { chunk[offset] = 1 }
    chunks = append(chunks, chunk)
  }
  fmt.Print("memory-unbounded:", len(chunks))
}
`)
  expect(memory.response.status(), memory.text).toBe(200)
  expect(JSON.parse(memory.text)).toMatchObject({ status: 'runtime_error' })
  expect(memory.text).not.toContain('memory-unbounded')

  const processes = await run(`package main
import ("fmt"; "os/exec")
func main() {
  commands := make([]*exec.Cmd, 0, 100)
  defer func() {
    for _, command := range commands {
      _ = command.Process.Kill()
      _, _ = command.Process.Wait()
    }
  }()
  for index := 0; index < 100; index++ {
    command := exec.Command("/bin/sleep", "10")
    if err := command.Start(); err != nil { fmt.Printf("process-blocked:%d", index); return }
    commands = append(commands, command)
  }
  fmt.Print("process-unbounded")
}
`)
  expect(processes.response.status(), processes.text).toBe(200)
  const processResult = JSON.parse(processes.text) as { status: string; stdout: string }
  expect(processResult.status).toBe('accepted')
  expect(processResult.stdout).toMatch(/^process-blocked:\d+$/)
  expect(Number(processResult.stdout.split(':')[1])).toBeLessThan(64)

  const file = await run(`package main
import ("fmt"; "os")
func main() {
  if err := os.WriteFile("oversized.bin", make([]byte, 128 << 10), 0o600); err != nil {
    fmt.Print("file-blocked")
    return
  }
  fmt.Print("file-unbounded")
}
`)
  expect(file.response.status(), file.text).toBe(200)
  expect(JSON.parse(file.text)).toMatchObject({ status: 'accepted', stdout: 'file-blocked' })

  const output = await run(`package main
import ("fmt"; "strings")
func main() { fmt.Print(strings.Repeat("x", 128 << 10)) }
`)
  expect(output.response.status(), output.text).toBe(503)
  expect(output.text.length).toBeLessThan(1024)
  expect(JSON.parse(output.text)).toMatchObject({ code: 'runner_unavailable' })

  const oversizedSource = await run('x'.repeat(32 * 1024 + 1))
  expect(oversizedSource.response.status(), oversizedSource.text).toBe(400)
  expect(JSON.parse(oversizedSource.text)).toMatchObject({ code: 'practice_run_invalid' })

  let rateLimited: { status: number; retryAfter: string | undefined; text: string } | undefined
  for (let attempt = 0; attempt < 80; attempt++) {
    const response = await page.context().request.post(`${apiURL}/api/v1/practice/spike/run`, {
      headers: { Authorization: authorization },
      data: { source: '', stdin: '' },
    })
    const text = await response.text()
    if (response.status() === 429) {
      rateLimited = {
        status: response.status(),
        retryAfter: response.headers()['retry-after'],
        text,
      }
      break
    }
    expect(response.status(), text).toBe(400)
  }
  expect(rateLimited?.status).toBe(429)
  expect(Number(rateLimited?.retryAfter)).toBeGreaterThanOrEqual(1)
  expect(JSON.parse(rateLimited?.text ?? '{}')).toMatchObject({ code: 'practice_rate_limited' })
})

test('profile persists preferences and stores a private avatar', async ({ page }) => {
  await loginStudentAtBaseline(page)
  await page.goto('/profile')

  try {
    const displayName = page.getByRole('textbox', { name: 'ОТОБРАЖАЕМОЕ ИМЯ' })
    const csharpPreference = page.getByRole('checkbox', { name: /Сравнения с C#/ })
    const png = Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
      'base64',
    )

    await expectNoAccessibilityViolations(page)

    await displayName.fill('UNSAVED-PROBE')
    await page.locator('input[type="file"]').setInputFiles({
      name: 'avatar.png',
      mimeType: 'image/png',
      buffer: png,
    })
    await expect(page.getByText('Аватар сохранён.')).toBeVisible()
    await expect(displayName).toHaveValue('UNSAVED-PROBE')
    await expect(page.getByAltText('Аватар пользователя')).toBeVisible()

    await displayName.fill('Student QA')
    await csharpPreference.check()
    await page.getByRole('button', { name: 'Сохранить профиль' }).click()
    await expect(page.getByText('Профиль сохранён.')).toBeVisible()
    await expect(page.locator('.system-readout')).toContainText('Student QA')

    await page.reload()
    await expect(displayName).toHaveValue('Student QA')
    await expect(csharpPreference).toBeChecked()
  } finally {
    if (!page.isClosed()) await resetStudentProfile(page)
  }
})

test('student is redirected away from the admin route', async ({ page }) => {
  await loginStudentAtBaseline(page)
  await page.goto('/admin')
  await expect(page).toHaveURL(`${frontendURL}/`)
})

test('comments preserve replies through moderation and enforce reversible author restrictions', async ({ page, browser }) => {
  const rootText = 'E2E вопрос по уроку'
  const replyText = 'E2E ответ администратора'
  await loginStudentAtBaseline(page)
  await page.goto('/course/lessons/first-go-file')
  const studentDiscussion = page.getByRole('region', { name: 'Обсуждение урока' })
  await studentDiscussion.getByRole('textbox', { name: 'Новый комментарий' }).fill(rootText)
  await studentDiscussion.getByRole('button', { name: 'Отправить' }).click()
  await expect(studentDiscussion.getByText(rootText, { exact: true })).toBeVisible()

  const adminContext = await browser.newContext({ baseURL: frontendURL })
  const adminPage = await adminContext.newPage()
  try {
    await login(adminPage, admin)
    await adminPage.goto('/course/lessons/first-go-file')
    const adminDiscussion = adminPage.getByRole('region', { name: 'Обсуждение урока' })
    const rootThread = adminDiscussion.locator('.comment-thread').filter({ hasText: rootText })
    await expect(rootThread).toBeVisible()
    await rootThread.getByRole('button', { name: 'Ответить' }).click()
    await rootThread.getByRole('textbox', { name: /Ответ для/ }).fill(replyText)
    await rootThread.locator('form').getByRole('button', { name: 'Ответить' }).click()
    await expect(rootThread.getByText(replyText, { exact: true })).toBeVisible()

    await adminPage.goto('/admin/comments')
    await expect(adminPage.getByRole('heading', { name: 'Модерация обсуждений' })).toBeVisible()
    const moderationRoot = adminPage.locator('.moderation-list > li').filter({ hasText: rootText })
    await moderationRoot.getByRole('button', { name: 'Скрыть' }).click()
    await expect(moderationRoot.getByRole('button', { name: 'Вернуть' })).toBeVisible()
    await moderationRoot.getByRole('button', { name: 'Ограничить автора' }).click()
    await expect(moderationRoot.getByRole('button', { name: 'Снять ограничение' })).toBeVisible()
    await expectNoAccessibilityViolations(adminPage)
    await expect(adminPage).toHaveScreenshot('community-moderation.png', {
      fullPage: true,
      animations: 'disabled',
      stylePath: screenshotStyle,
    })

    await page.reload()
    await expect(studentDiscussion.getByText('Комментарий скрыт модератором.')).toBeVisible()
    await expect(studentDiscussion.getByText(replyText, { exact: true })).toBeVisible()
    await studentDiscussion.getByRole('textbox', { name: 'Новый комментарий' }).fill('Заблокированная запись')
    await studentDiscussion.getByRole('button', { name: 'Отправить' }).click()
    await expect(studentDiscussion.getByRole('alert')).toContainText('Администратор временно ограничил')

    await moderationRoot.getByRole('button', { name: 'Снять ограничение' }).click()
    await expect(moderationRoot.getByRole('button', { name: 'Ограничить автора' })).toBeVisible()
    await studentDiscussion.getByRole('textbox', { name: 'Новый комментарий' }).fill('После снятия ограничения')
    await studentDiscussion.getByRole('button', { name: 'Отправить' }).click()
    const restoredComment = studentDiscussion.locator('.comment-thread').filter({ hasText: 'После снятия ограничения' })
    await expect(restoredComment).toBeVisible()
    await restoredComment.getByRole('button', { name: 'Удалить' }).click()
    await expect(studentDiscussion.getByText('Комментарий удалён.')).toBeVisible()
  } finally {
    await adminContext.close()
  }
})

test('admin ZIP import becomes a read-only project with annotations and comments', async ({ page, browser }) => {
  test.setTimeout(60_000)
  const projectTitle = 'E2E HTTP reference'
  const annotation = 'Composition root keeps transport wiring explicit.'
  const comment = 'Проверил immutable snapshot.'
  const archive = storedZIP([
    {
      path: 'reference-project/README.md',
      content: '# HTTP Reference\n\nSafe project README.',
    },
    {
      path: 'reference-project/cmd/api/main.go',
      content: 'package main\n\nfunc main() {}\n',
    },
    {
      path: 'reference-project/assets/logo.bin',
      content: Buffer.from([0, 1, 2, 3]),
    },
  ])

  await login(page, admin)
  await page.goto('/admin/projects')
  await expect(page.getByRole('heading', { name: 'Project Library' })).toBeVisible()
  await page.getByLabel('TITLE').fill(projectTitle)
  await page.getByLabel('DESCRIPTION').fill('Bounded ZIP reference for the acceptance journey.')
  await page.getByLabel('TOPICS').fill('Go, HTTP')
  await page.getByLabel('TECHNOLOGIES').fill('net/http')
  await page.getByLabel('PRACTICES').fill('Testing, Explicit DI')
  await page.getByLabel('ZIP ARCHIVE').setInputFiles({
    name: 'reference-project.zip',
    mimeType: 'application/zip',
    buffer: archive,
  })
  await page.getByRole('button', { name: 'Создать snapshot' }).click()
  await expect(page.getByText('SNAPSHOT #1 СОХРАНЁН')).toBeVisible()
  await expect(page).toHaveScreenshot('admin-projects.png', {
    fullPage: true,
    animations: 'disabled',
    stylePath: screenshotStyle,
  })
  await page.getByRole('link', { name: /Открыть viewer/ }).click()

  await expect(page.getByRole('heading', { name: projectTitle })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'HTTP Reference', exact: true })).toBeVisible()
  await expect(page.getByRole('treeitem')).toHaveCount(6)
  const mainFile = page.getByRole('treeitem').filter({ hasText: 'main.go' }).getByRole('button')
  await mainFile.focus()
  await expect(mainFile).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.locator('.project-source-panel .monaco-editor')).toBeVisible()
  await expect(page.locator('.project-source-panel .view-lines')).toContainText('package main')
  await page.getByRole('treeitem').filter({ hasText: 'logo.bin' }).getByRole('button').click()
  await expect(page.getByText('не возвращается browser как text')).toBeVisible()

  const annotationConsole = page.getByRole('region', { name: 'Управление пояснениями' })
  await annotationConsole.locator('label').filter({ hasText: /^TARGET/ }).locator('select').selectOption('line')
  await annotationConsole.locator('label').filter({ hasText: /^FILE/ }).locator('select').selectOption('cmd/api/main.go')
  await annotationConsole.getByLabel('LINE START').fill('1')
  await annotationConsole.getByLabel('LINE END').fill('3')
  await annotationConsole.getByLabel('PLAIN TEXT').fill(annotation)
  await annotationConsole.getByRole('button', { name: 'Добавить пояснение' }).click()
  await expect(page.getByText(annotation, { exact: true }).first()).toBeVisible()
  await mainFile.click()
  await expect(page.locator('.project-source-panel .view-lines')).toContainText('package main')
  await expect(page.locator('.project-annotations-panel').getByText(annotation, { exact: true })).toBeVisible()

  const discussion = page.getByRole('region', { name: 'Обсуждение проекта' })
  await discussion.getByRole('textbox', { name: 'Новый комментарий' }).fill(comment)
  await discussion.getByRole('button', { name: 'Отправить' }).click()
  await expect(discussion.getByText(comment, { exact: true })).toBeVisible()
  await expectNoAccessibilityViolations(page)
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await expect(page).toHaveScreenshot('project-viewer.png', {
    fullPage: true,
    animations: 'disabled',
    stylePath: screenshotStyle,
  })

  const studentContext = await browser.newContext({ baseURL: frontendURL })
  const studentPage = await studentContext.newPage()
  try {
    await login(studentPage)
    await studentPage.goto('/projects')
    await expect(studentPage.getByText(projectTitle, { exact: true })).toBeVisible()
    await studentPage.getByLabel('ПОИСК').fill('HTTP reference')
    await studentPage.getByRole('button', { name: 'Найти' }).click()
    await expect(studentPage.locator('.project-card')).toHaveCount(1)
    await studentPage.getByRole('link', { name: /ОТКРЫТЬ/ }).click()
    await studentPage.getByRole('treeitem').filter({ hasText: 'main.go' }).getByRole('button').click()
    await expect(studentPage.getByText(annotation, { exact: true })).toBeVisible()
    await expect(studentPage.getByRole('region', { name: 'Обсуждение проекта' }).getByText(comment, { exact: true })).toBeVisible()
    await expect(studentPage.getByRole('button', { name: 'Новый snapshot' })).toHaveCount(0)
  } finally {
    await studentContext.close()
  }
})

test('keyboard can skip the console chrome and focus the main content', async ({ page }) => {
  await loginStudentAtBaseline(page)
  await expect(page.getByRole('heading', { name: 'Go Backend', exact: true })).toBeVisible()
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())

  await page.keyboard.press('Tab')
  const skipLink = page.getByRole('link', { name: 'К содержимому' })
  await expect(skipLink).toBeFocused()
  await page.keyboard.press('Enter')

  await expect(page.locator('#main-content')).toBeFocused()
})

test('admin route is visible and independently authorized by the API', async ({ page }) => {
  await login(page, admin)
  await page.getByRole('link', { name: 'Админ' }).click()
  await expect(page.getByRole('heading', { name: 'Управление платформой' })).toBeVisible()
  await expect(page.getByText('Access verified')).toBeVisible()
  const lessonEditor = page.getByRole('region', { name: 'Публикация урока' })
  await expect(lessonEditor).toBeVisible()
  await expect(lessonEditor.getByText('REV 1', { exact: true })).toBeVisible()
  await expectNoAccessibilityViolations(page)
  await expect(page).toHaveScreenshot('admin.png', {
    fullPage: true,
    animations: 'disabled',
    stylePath: screenshotStyle,
  })
})

test('admin publishes a preview and the student reads only the published lesson', async ({ browser, page }) => {
  const marker = 'E2E опубликованная редакция'
  const tableMarker = 'goroutine'
  let studentLoggedIn = false
  const studentContext = await browser.newContext()
  const studentPage = await studentContext.newPage()
  await page.route('https://www.youtube-nocookie.com/**', (route) => route.abort())
  await studentPage.route('https://www.youtube-nocookie.com/**', (route) => route.abort())

  async function publishSummary(summary: string) {
    const editor = page.getByRole('region', { name: 'Публикация урока' })
    await editor.getByLabel('Краткое описание').fill(summary)
    await editor.getByRole('button', { name: 'Сохранить draft' }).click()
    await expect(editor.getByText('Черновик сохранён.')).toBeVisible()
    await editor.getByRole('button', { name: 'Открыть preview' }).click()
    await expect(editor.getByText('Preview готов. Проверьте его перед публикацией.')).toBeVisible()
    await expect(editor.getByText(summary, { exact: true })).toBeVisible()
    await expect(editor.locator('.admin-preview table')).toContainText(tableMarker)
    await expect(editor.locator('.admin-preview iframe')).toHaveAttribute(
      'src',
      'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ',
    )
    await expect(editor.locator('.admin-preview img')).toHaveAttribute('alt', 'content-diagram')
    await editor.getByRole('button', { name: 'Опубликовать' }).click()
    await expect(editor.getByText(/Опубликована версия \d+\./)).toBeVisible()
  }

  try {
    await login(page, admin)
    await page.goto('/admin')
    const tree = page.getByRole('region', { name: 'Дерево курса' })
    await tree.getByRole('button', { name: '+ РАЗДЕЛ' }).click()
    const newSection = tree.locator('.admin-tree-section').last()
    await newSection.getByRole('button', { name: '+ МОДУЛЬ' }).click()
    await newSection.getByRole('button', { name: '+ УРОК' }).click()
    await tree.getByRole('button', { name: 'Сохранить дерево' }).click()
    await expect(tree.getByText('Дерево курса сохранено.')).toBeVisible()
    await expect(tree.getByRole('button', { name: 'Новый урок' })).toBeVisible()

    const editor = page.getByRole('region', { name: 'Публикация урока' })
    const summary = editor.getByLabel('Краткое описание')
    await expect(summary).toBeVisible()
    const blockTools = editor.getByRole('group', { name: 'Добавить блок' })
    await blockTools.getByRole('button', { name: 'Table' }).click()
    const tableBlock = editor.locator('.admin-block-card').last()
    await tableBlock.getByLabel('Таблица (Markdown)').fill(
      `| Go | C# |\n| --- | --- |\n| ${tableMarker} | Task |`,
    )
    await blockTools.getByRole('button', { name: 'YouTube' }).click()
    const videoBlock = editor.locator('.admin-block-card').last()
    await videoBlock.getByLabel('Безопасная YouTube-ссылка').fill(
      'https://youtu.be/dQw4w9WgXcQ',
    )
    await blockTools.getByRole('button', { name: 'Image' }).click()
    const imageBlock = editor.locator('.admin-block-card').last()
    const png = Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
      'base64',
    )
    await imageBlock.locator('input[type="file"]').setInputFiles({
      name: 'content-diagram.png',
      mimeType: 'image/png',
      buffer: png,
    })
    await expect(imageBlock).toContainText('ASSET / content-asset-')
    await publishSummary(marker)

    await login(studentPage)
    studentLoggedIn = true
    await studentPage.goto('/profile')
    const csharpPreference = studentPage.getByRole('checkbox', { name: /Сравнения с C#/ })
    await csharpPreference.check()
    await studentPage.getByRole('button', { name: 'Сохранить профиль' }).click()
    await expect(studentPage.getByText('Профиль сохранён.')).toBeVisible()

    await studentPage.goto('/course')
    await studentPage.getByRole('link', { name: 'Открыть урок' }).click()
    await expect(studentPage).toHaveURL(/\/course\/lessons\/first-go-file$/)
    await expect(studentPage.getByText(marker, { exact: true })).toBeVisible()
    await expect(studentPage.locator('.lesson-block--table')).toContainText(tableMarker)
    await expect(studentPage.locator('.lesson-block--video iframe')).toHaveAttribute(
      'src',
      'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ',
    )
    await expect(studentPage.getByAltText('content-diagram')).toBeVisible()
    await expect(studentPage.locator('.lesson-block--comparison')).toHaveAttribute('open', '')
    await expectNoAccessibilityViolations(studentPage)

    await expect(studentPage.locator('body')).toHaveScreenshot('lesson.png', {
      animations: 'disabled',
      stylePath: screenshotStyle,
    })
  } finally {
    if (studentLoggedIn && !studentPage.isClosed()) {
      await resetStudentProfile(studentPage)
    }
    await studentContext.close()
  }
})
