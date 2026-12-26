import { expect, test } from "@playwright/test";

const pad = (value: number) => String(value).padStart(2, "0");

// End-to-end booking flow against the real backend and Vite dev server:
// a guest goes from picking an appointment type to the confirmation screen,
// and the owner sees the created appointment in the upcoming list.
test("guest books a free slot and the owner sees the appointment", async ({ page, request }) => {
  // Unique per run so a reused server with leftover data cannot break locators.
  const runId = Date.now();
  const typeName = `Знакомство ${runId}`;
  const guestName = "Анна Тестова";
  const guestEmail = `guest-${runId}@example.com`;

  // The in-memory store starts empty: create an appointment type through the
  // API (proxied by Vite to the backend).
  const createdType = await request.post("/api/appointment-types", {
    data: { name: typeName, description: "Короткий звонок", durationMinutes: 30 },
  });
  expect(createdType.status()).toBe(201);

  // Pick a day a few days ahead so the chosen slot cannot expire while the
  // test fills the form, even late in the owner's working day.
  const now = new Date();
  const targetDay = new Date(
    Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + 3),
  );
  const targetDateKey = `${targetDay.getUTCFullYear()}-${pad(targetDay.getUTCMonth() + 1)}-${pad(
    targetDay.getUTCDate(),
  )}`;
  const targetDayAttr = `${pad(targetDay.getUTCDate())}.${pad(targetDay.getUTCMonth() + 1)}.${targetDay.getUTCFullYear()}`;

  await page.goto("/types");
  const typeCard = page.locator("[data-slot=card]").filter({ hasText: typeName });
  await expect(typeCard).toBeVisible();
  await expect(typeCard).toContainText("Длительность: 30 минут");
  await typeCard.getByRole("link", { name: "Выбрать время" }).click();

  await expect(page).toHaveURL(/\/dates\?/);
  await expect(page.getByRole("heading", { name: "Выберите день и время" })).toBeVisible();

  if (targetDay.getUTCMonth() !== now.getUTCMonth()) {
    await page.getByRole("button", { name: "Перейти к следующему месяцу" }).click();
  }
  const slotsLoaded = page.waitForResponse(
    (response) => response.url().includes(`/api/dates/${targetDateKey}/slots`) && response.ok(),
  );
  await page.locator(`button[data-day="${targetDayAttr}"]`).click();
  await slotsLoaded;

  const freeSlot = page.getByRole("button", { name: /Свободен/ }).first();
  await expect(freeSlot).toBeVisible();
  const timeMatch = /(\d{2}:\d{2})\s*–\s*(\d{2}:\d{2})/.exec(await freeSlot.innerText());
  expect(timeMatch).not.toBeNull();
  const [, startTime, endTime] = timeMatch ?? [];
  await freeSlot.click();

  await page.getByRole("link", { name: "Продолжить" }).click();
  await expect(page).toHaveURL(/\/book\?/);
  await page.getByLabel("Имя").fill(guestName);
  await page.getByLabel("Email").fill(guestEmail);
  await page.getByRole("button", { name: "Записаться" }).click();

  // Confirmation receipt for the created appointment.
  await expect(page).toHaveURL(/\/confirmation\?/);
  await expect(page.getByRole("heading", { name: "Запись подтверждена" })).toBeVisible();
  await expect(page.getByText(`${startTime} – ${endTime}`)).toBeVisible();
  await expect(page.getByText(`${typeName} · 30 мин`)).toBeVisible();
  await expect(page.getByText(guestName)).toBeVisible();
  await expect(page.getByText(guestEmail)).toBeVisible();

  // The owner sees the new appointment in the upcoming list.
  await page.getByRole("link", { name: "Встречи" }).click();
  await expect(page).toHaveURL(/\/appointments$/);
  await expect(page.getByRole("heading", { name: "Предстоящие встречи" })).toBeVisible();
  const appointmentRow = page.getByRole("row").filter({ hasText: guestEmail });
  await expect(appointmentRow).toBeVisible();
  await expect(appointmentRow).toContainText(guestName);
  await expect(appointmentRow).toContainText(typeName);
  await expect(appointmentRow).toContainText(`${startTime}–${endTime}`);
  await expect(appointmentRow).toContainText("30 мин");
});
