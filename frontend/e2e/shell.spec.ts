import AxeBuilder from '@axe-core/playwright'
import { expect, type Page, test } from '@playwright/test'
import { execFile } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const screenshotStyle = fileURLToPath(new URL('./screenshot.css', import.meta.url))
const repoRoot = fileURLToPath(new URL('../..', import.meta.url))
const execFileAsync = promisify(execFile)
const frontendURL = 'http://localhost:13100'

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
  await page.getByLabel('Username or email').fill(credentials.username)
  await page.getByLabel('Password', { exact: true }).fill(credentials.password)
  await page.getByRole('button', { name: 'Sign In' }).click()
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

test('student authenticates through PKCE and sees the approved chrome surface', async ({ page }) => {
  await loginStudentAtBaseline(page)
  await expect(page.getByRole('heading', { name: 'Go Backend', exact: true })).toBeVisible()
  await expect(page.locator('.hero-gopher')).toBeVisible()
  await expect(page.locator('.masthead-gopher')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Админ' })).toHaveCount(0)
  await expectNoAccessibilityViolations(page)
  await expect(page).toHaveScreenshot('dashboard.png', {
    fullPage: true,
    animations: 'disabled',
  })
})

test('desktop shell fills a wide viewport with minimal outer gutters', async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 })
  await loginStudentAtBaseline(page)

  const shell = await page.locator('.site-frame').boundingBox()

  expect(shell).not.toBeNull()
  expect(shell?.x).toBe(32)
  expect(shell?.width).toBe(1856)
})

test('course and lazy Monaco practice surfaces remain navigable', async ({ page }) => {
  await loginStudentAtBaseline(page)
  await page.goto('/course')
  await expect(page.getByRole('heading', { name: 'Go Backend', exact: true })).toBeVisible()
  await expect(page.locator('.page-mascot--course')).toBeVisible()

  await page.getByRole('link', { name: 'Go Backend — на главную' }).click()
  await expect(page).toHaveURL(`${frontendURL}/`)

  await page.goto('/practice/prototype')
  await expect(page.getByRole('heading', { name: 'Поверхность практики' })).toBeVisible()
  await expect(page.locator('.page-mascot--practice')).toBeVisible()
  await expect(page.getByText('main.go')).toBeVisible()
  await expect(page.locator('.monaco-editor')).toBeVisible()
  await expect(page).toHaveScreenshot('practice.png', {
    fullPage: true,
    animations: 'disabled',
  })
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
  await expect(page.getByRole('region', { name: 'Публикация урока' })).toBeVisible()
  await expectNoAccessibilityViolations(page)
  await expect(page).toHaveScreenshot('admin.png', {
    fullPage: true,
    animations: 'disabled',
    stylePath: screenshotStyle,
  })
})

test('admin publishes a preview and the student reads only the published lesson', async ({ browser, page }) => {
  const marker = 'E2E опубликованная редакция'
  let studentLoggedIn = false
  const studentContext = await browser.newContext()
  const studentPage = await studentContext.newPage()

  async function publishSummary(summary: string) {
    const editor = page.getByRole('region', { name: 'Публикация урока' })
    await editor.getByLabel('Краткое описание').fill(summary)
    await editor.getByRole('button', { name: 'Сохранить draft' }).click()
    await expect(editor.getByText('Черновик сохранён.')).toBeVisible()
    await editor.getByRole('button', { name: 'Открыть preview' }).click()
    await expect(editor.getByText('Preview готов. Проверьте его перед публикацией.')).toBeVisible()
    await expect(editor.getByText(summary, { exact: true })).toBeVisible()
    await editor.getByRole('button', { name: 'Опубликовать' }).click()
    await expect(editor.getByText(/Опубликована версия \d+\./)).toBeVisible()
  }

  try {
    await login(page, admin)
    await page.goto('/admin')
    const editor = page.getByRole('region', { name: 'Публикация урока' })
    const summary = editor.getByLabel('Краткое описание')
    await expect(summary).toBeVisible()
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
    await expect(studentPage.locator('.lesson-block--comparison')).toHaveAttribute('open', '')
    await expectNoAccessibilityViolations(studentPage)

    await expect(studentPage).toHaveScreenshot('lesson.png', {
      fullPage: true,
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
