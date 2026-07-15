import { expect, type Page, test } from '@playwright/test'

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
  await expect(page).toHaveURL('http://localhost:3100/')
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

test('student authenticates through PKCE and sees the approved chrome surface', async ({ page }) => {
  await login(page)
  await expect(page.getByRole('heading', { name: 'Go Backend', exact: true })).toBeVisible()
  await expect(page.locator('.hero-gopher')).toBeVisible()
  await expect(page.locator('.masthead-gopher')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Админ' })).toHaveCount(0)
  await expect(page).toHaveScreenshot('dashboard.png', {
    fullPage: true,
    animations: 'disabled',
  })
})

test('desktop shell fills a wide viewport with minimal outer gutters', async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 })
  await login(page)

  const shell = await page.locator('.site-frame').boundingBox()

  expect(shell).not.toBeNull()
  expect(shell?.x).toBe(32)
  expect(shell?.width).toBe(1856)
})

test('course and lazy Monaco practice surfaces remain navigable', async ({ page }) => {
  await login(page)
  await page.goto('/course')
  await expect(page.getByRole('heading', { name: 'Учебный маршрут' })).toBeVisible()
  await expect(page.locator('.page-mascot--course')).toBeVisible()

  await page.getByRole('link', { name: 'Go Backend — на главную' }).click()
  await expect(page).toHaveURL('http://localhost:3100/')

  await page.goto('/course/lessons/prototype')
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
  await login(page)
  await resetStudentProfile(page)

  try {
    const displayName = page.getByRole('textbox', { name: 'ОТОБРАЖАЕМОЕ ИМЯ' })
    const csharpPreference = page.getByRole('checkbox', { name: /Сравнения с C#/ })
    const png = Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
      'base64',
    )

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
  await login(page)
  await page.goto('/admin')
  await expect(page).toHaveURL('http://localhost:3100/')
})

test('admin route is visible and independently authorized by the API', async ({ page }) => {
  await login(page, admin)
  await page.getByRole('link', { name: 'Админ' }).click()
  await expect(page.getByRole('heading', { name: 'Управление платформой' })).toBeVisible()
  await expect(page.getByText('Access verified')).toBeVisible()
})
