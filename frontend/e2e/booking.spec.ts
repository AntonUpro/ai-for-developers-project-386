import { expect, test, type Page } from '@playwright/test'
import { cleanDatabase } from './database'

const fixedNow = new Date('2026-06-15T06:00:00Z')
const eventTypeId = 'consultation-30'
const eventTypeName = 'Консультация'
const firstDate = '2026-06-15'
const firstSlot = '2026-06-15T06:30:00Z'
const secondSlot = '2026-06-15T07:00:00Z'
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

test.describe.configure({ mode: 'serial' })

test.beforeEach(async () => {
  await cleanDatabase()
})

async function createEventTypeThroughOwnerUI(page: Page): Promise<void> {
  await page.goto('/event-types')
  await page.locator('#event-type-id').fill(eventTypeId)
  await page.locator('#event-type-name').fill(eventTypeName)
  await page.locator('#event-type-description').fill('Разберём текущую задачу.')
  await page.locator('#event-type-duration').fill('30')
  await page.getByRole('button', { name: 'Создать Тип события' }).click()

  await expect(page.getByText('Тип события создан')).toBeVisible()
  await expect(page.getByText(eventTypeName, { exact: true })).toBeVisible()
}

async function openBookingPage(page: Page): Promise<void> {
  await page.clock.setFixedTime(fixedNow)
  await page.goto('/book')

  await expect(page.getByRole('heading', { name: 'Запись на звонок' })).toBeVisible()
  await expect(page.locator(`[data-event-type="${eventTypeId}"]`)).toHaveAttribute(
    'aria-pressed',
    'true',
  )
  await expect(page.locator(`[data-date="${firstDate}"]`)).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator(`[data-start-at="${firstSlot}"]`)).toBeVisible()
}

async function fillGuestData(page: Page, name: string, email: string): Promise<void> {
  await page.locator('#booking-guest-name').fill(name)
  await page.locator('#booking-guest-email').fill(email)
}

async function submitBooking(page: Page): Promise<void> {
  await page.getByRole('button', { name: 'Забронировать' }).click()
}

async function expectConfirmation(page: Page): Promise<void> {
  await expect(page.getByRole('heading', { name: 'Бронирование подтверждено' })).toBeVisible()
  const confirmation = page.locator('.booking-confirmation')
  await expect(confirmation).toContainText(eventTypeName)
  await expect(confirmation).toContainText('15 июня 2026, понедельник')
  await expect(confirmation).toContainText('30 минут')
  await expect(confirmation.locator('code')).toHaveText(uuidPattern)
}

async function expectNoHorizontalOverflow(page: Page): Promise<void> {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  )
  expect(overflow).toBeLessThanOrEqual(0)
}

test('два контекста конфликтуют за Слот, второй сохраняет данные и успешно бронирует', async ({
  browser,
}) => {
  const desktop = { width: 1440, height: 1100 }
  const ownerContext = await browser.newContext({ viewport: desktop })
  const ownerPage = await ownerContext.newPage()
  await createEventTypeThroughOwnerUI(ownerPage)

  const firstContext = await browser.newContext({ viewport: desktop })
  const firstPage = await firstContext.newPage()
  const secondContext = await browser.newContext({ viewport: desktop })
  const secondPage = await secondContext.newPage()

  await openBookingPage(firstPage)
  await openBookingPage(secondPage)

  await firstPage.locator(`[data-start-at="${firstSlot}"]`).click()
  await secondPage.locator(`[data-start-at="${firstSlot}"]`).click()
  await fillGuestData(firstPage, 'Первый Гость', 'first@example.com')
  await fillGuestData(secondPage, 'Второй Гость', 'second@example.com')

  await submitBooking(firstPage)
  await expectConfirmation(firstPage)

  await submitBooking(secondPage)
  await expect(secondPage.getByRole('alert')).toContainText(
    'Это время уже занято. Выберите другой Слот.',
  )
  await expect(secondPage.locator(`[data-start-at="${firstSlot}"]`)).toHaveCount(0)
  await expect(secondPage.locator('#booking-guest-name')).toHaveValue('Второй Гость')
  await expect(secondPage.locator('#booking-guest-email')).toHaveValue('second@example.com')
  await expect(secondPage.locator(`[data-date="${firstDate}"]`)).toHaveAttribute(
    'aria-pressed',
    'true',
  )
  await expect(secondPage.locator('.booking-confirmation')).toHaveCount(0)

  await expect(secondPage.locator(`[data-start-at="${secondSlot}"]`)).toBeVisible()
  await secondPage.locator(`[data-start-at="${secondSlot}"]`).click()
  await submitBooking(secondPage)
  await expectConfirmation(secondPage)

  await ownerContext.close()
  await firstContext.close()
  await secondContext.close()
})

test('desktop 1440×1100: Владелец видит Бронирование Гостя в предстоящем списке', async ({
  browser,
}) => {
  const desktop = { width: 1440, height: 1100 }
  const ownerContext = await browser.newContext({ viewport: desktop })
  const ownerPage = await ownerContext.newPage()
  await createEventTypeThroughOwnerUI(ownerPage)

  const guestContext = await browser.newContext({ viewport: desktop })
  const guestPage = await guestContext.newPage()
  await openBookingPage(guestPage)

  await guestPage.locator(`[data-start-at="${firstSlot}"]`).click()
  await fillGuestData(guestPage, 'Гость Владельца', 'owner-guest@example.com')
  await submitBooking(guestPage)
  await expectConfirmation(guestPage)

  const bookingId = await guestPage.locator('.booking-confirmation code').innerText()
  expect(bookingId).toMatch(uuidPattern)

  await ownerPage.goto('/bookings')
  await expect(
    ownerPage.getByRole('heading', { name: 'Предстоящие бронирования' }),
  ).toBeVisible()
  await expect(ownerPage.getByText('Московское время (Europe/Moscow)')).toBeVisible()
  await expect(ownerPage.locator('.bookings-group__title')).toHaveText(
    '15 июня 2026, понедельник',
  )

  const cards = ownerPage.locator('.booking-card')
  await expect(cards).toHaveCount(1)
  await expect(cards.first()).toContainText(eventTypeName)
  await expect(cards.first()).toContainText('09:30–10:00')
  await expect(cards.first()).toContainText('30 минут')
  await expect(cards.first()).toContainText('Гость Владельца')
  await expect(cards.first().locator('a')).toHaveAttribute(
    'href',
    'mailto:owner-guest@example.com',
  )
  await expect(ownerPage.locator('.bookings-list')).not.toContainText(bookingId)
  await expectNoHorizontalOverflow(ownerPage)

  await ownerContext.close()
  await guestContext.close()
})

test.describe('mobile 390×844', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('гостевой сценарий доходит до подтверждения без горизонтального переполнения', async ({
    page,
  }) => {
    await createEventTypeThroughOwnerUI(page)
    await openBookingPage(page)
    await expectNoHorizontalOverflow(page)

    await expect(page.locator(`[data-start-at="${firstSlot}"]`)).toBeVisible()
    const slotBox = await page.locator(`[data-start-at="${firstSlot}"]`).boundingBox()
    expect(slotBox?.height ?? 0).toBeGreaterThanOrEqual(44)

    await page.locator(`[data-start-at="${firstSlot}"]`).click()
    await fillGuestData(page, 'Мобильный Гость', 'mobile@example.com')
    await expectNoHorizontalOverflow(page)

    const submitButton = page.getByRole('button', { name: 'Забронировать' })
    const submitBox = await submitButton.boundingBox()
    expect(submitBox?.height ?? 0).toBeGreaterThanOrEqual(44)

    await submitBooking(page)
    await expectConfirmation(page)
    await expectNoHorizontalOverflow(page)
  })
})
