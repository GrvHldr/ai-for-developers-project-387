import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";

import { listAppointments } from "@/api/gen";
import type { Appointment } from "@/api/gen";
import { timezoneLabel } from "@/lib/booking-dates";
import { appointmentFixture } from "@/test/fixtures";

import App from "./App";

// The generated SDK hits the real backend. Mock it so route smoke tests
// stay offline and deterministic.
vi.mock("@/api/gen", () => ({
  listAppointmentTypes: vi.fn(() => Promise.resolve({ data: [], error: null })),
  createAppointmentType: vi.fn(() =>
    Promise.resolve({
      data: {
        id: "type-1",
        name: "Intro call",
        description: "Short call",
        durationMinutes: 30,
      },
      error: null,
    }),
  ),
  listAppointments: vi.fn(() => Promise.resolve({ data: [], error: null })),
  listAvailableDates: vi.fn(() => Promise.resolve({ data: [], error: null })),
  listSlots: vi.fn(() => Promise.resolve({ data: [], error: null })),
}));

const listAppointmentsMock = vi.mocked(listAppointments);

function appointment(overrides: Partial<Appointment> = {}): Appointment {
  return appointmentFixture({
    createdAt: new Date(2026, 11, 20, 12, 0, 0).toISOString(),
    startsAt: new Date(2026, 11, 22, 17, 0, 0).toISOString(),
    ...overrides,
  });
}

function renderAppAt(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <App />
    </MemoryRouter>,
  );
}

function tableForColumnHeader(name: string): HTMLTableElement {
  const header = screen.getByRole("columnheader", { name });
  const table = header.closest("table");
  if (!table) {
    throw new Error(`No table found for column header ${name}`);
  }
  return table;
}

function summaryTable(): HTMLTableElement {
  return tableForColumnHeader("День");
}

function summaryRows(): HTMLElement[] {
  return within(summaryTable()).getAllByRole("row").slice(1);
}

beforeEach(() => {
  vi.clearAllMocks();
  listAppointmentsMock.mockReset();
  listAppointmentsMock.mockResolvedValue({ data: [], error: undefined });
});

afterEach(() => {
  vi.useRealTimers();
});

describe("App routing", () => {
  it('renders the landing page at "/"', () => {
    renderAppAt("/");

    expect(
      screen.getByRole("heading", { name: "Запишитесь на звонок в удобное время" }),
    ).toBeInTheDocument();
  });

  it('renders the appointment types page at "/types"', () => {
    renderAppAt("/types");

    expect(screen.getByRole("heading", { name: "Выберите тип встречи" })).toBeInTheDocument();
  });

  it('redirects from "/dates" without an appointment type to "/types"', () => {
    renderAppAt("/dates");

    expect(screen.getByRole("heading", { name: "Выберите тип встречи" })).toBeInTheDocument();
  });

  it('redirects from "/book" without a full booking triplet to "/types"', () => {
    renderAppAt("/book");

    expect(screen.getByRole("heading", { name: "Выберите тип встречи" })).toBeInTheDocument();
  });

  it('renders the admin page at "/admin"', () => {
    renderAppAt("/admin");

    expect(screen.getByRole("heading", { name: "Администрирование" })).toBeInTheDocument();
  });

  it('renders the appointment types admin page at "/admin/types"', async () => {
    renderAppAt("/admin/types");

    expect(screen.getByRole("heading", { name: "Типы встреч" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Создать тип встречи" })).toBeInTheDocument();
    expect(await screen.findByText("Типов встреч пока нет")).toBeInTheDocument();
  });

  it("shows the shared navigation on every route", () => {
    renderAppAt("/dates");

    expect(screen.getByRole("link", { name: "Календарь звонков" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Запись" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Встречи" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Админка" })).toBeInTheDocument();
  });

  it("orders the navigation as Запись, Встречи, Админка", () => {
    renderAppAt("/dates");

    const nav = screen.getByRole("navigation");
    const labels = within(nav)
      .getAllByRole("link")
      .map((link) => link.textContent);
    expect(labels).toEqual(["Запись", "Встречи", "Админка"]);
  });

  it("navigates to the upcoming appointments page via the nav link", async () => {
    const user = userEvent.setup();
    renderAppAt("/");

    await user.click(screen.getByRole("link", { name: "Встречи" }));

    expect(await screen.findByRole("heading", { name: "Предстоящие встречи" })).toBeInTheDocument();
  });

  it("navigates to the appointment types admin page via the nav link", async () => {
    const user = userEvent.setup();
    renderAppAt("/");

    await user.click(screen.getByRole("link", { name: "Админка" }));

    expect(await screen.findByRole("heading", { name: "Типы встреч" })).toBeInTheDocument();
  });

  it("navigates to the booking flow via the landing page CTA", async () => {
    const user = userEvent.setup();
    renderAppAt("/");

    await user.click(screen.getByRole("link", { name: "Записаться на звонок" }));

    expect(
      await screen.findByRole("heading", { name: "Выберите тип встречи" }),
    ).toBeInTheDocument();
  });
});

describe("Upcoming appointments page (/appointments)", () => {
  it("loads only upcoming appointments from the server", async () => {
    renderAppAt("/appointments");

    expect(await screen.findByRole("heading", { name: "Предстоящие встречи" })).toBeInTheDocument();
    expect(listAppointmentsMock).toHaveBeenCalledWith({ query: { upcoming: true } });
  });

  it("renders a chronological table with full appointment details", async () => {
    const later = appointment({
      id: "appointment-later",
      appointmentTypeName: "Разбор",
      startsAt: new Date(2026, 11, 23, 10, 30, 0).toISOString(),
      durationMinutes: 60,
      guestName: "Анна Смирнова",
      guestEmail: "anna@example.com",
    });
    const earlier = appointment();
    listAppointmentsMock.mockResolvedValueOnce({ data: [later, earlier], error: undefined });

    renderAppAt("/appointments");

    expect(await screen.findByRole("heading", { name: "Предстоящие встречи" })).toBeInTheDocument();
    expect(
      screen.getByText(`Только встречи, которые ещё не начались · ${timezoneLabel()}`),
    ).toBeInTheDocument();
    expect(screen.getByText("Предстоящих встреч:")).toHaveTextContent("Предстоящих встреч: 2");

    for (const header of ["Когда", "Тип встречи", "Гость", "Email", "Длительность"]) {
      expect(screen.getByRole("columnheader", { name: header })).toBeInTheDocument();
    }

    const rows = within(tableForColumnHeader("Когда")).getAllByRole("row").slice(1);
    expect(rows).toHaveLength(2);

    const firstRow = within(rows[0]);
    expect(firstRow.getByText(/17:00\s*[–-]\s*17:30/)).toBeInTheDocument();
    expect(firstRow.getByText("вт, 22 дек.")).toBeInTheDocument();
    expect(firstRow.getByText("Консультация")).toBeInTheDocument();
    expect(firstRow.getByText("Иван Петров")).toBeInTheDocument();
    expect(firstRow.getByText("ivan@example.com")).toBeInTheDocument();
    expect(firstRow.getByText("30 мин")).toBeInTheDocument();

    const secondRow = within(rows[1]);
    expect(secondRow.getByText(/10:30\s*[–-]\s*11:30/)).toBeInTheDocument();
    expect(secondRow.getByText("ср, 23 дек.")).toBeInTheDocument();
    expect(secondRow.getByText("Разбор")).toBeInTheDocument();
    expect(secondRow.getByText("Анна Смирнова")).toBeInTheDocument();
    expect(secondRow.getByText("anna@example.com")).toBeInTheDocument();
    expect(secondRow.getByText("60 мин")).toBeInTheDocument();
  });

  it("shows a daily summary grouped by local day with counts, durations, and chronological order", async () => {
    const appointments = [
      appointment({
        id: "day-24-first",
        startsAt: new Date(2026, 11, 24, 9, 0, 0).toISOString(),
        durationMinutes: 30,
      }),
      appointment({
        id: "day-22",
        startsAt: new Date(2026, 11, 22, 17, 0, 0).toISOString(),
        durationMinutes: 30,
      }),
      appointment({
        id: "day-25-first",
        startsAt: new Date(2026, 11, 25, 8, 0, 0).toISOString(),
        durationMinutes: 750,
      }),
      appointment({
        id: "day-23-long",
        startsAt: new Date(2026, 11, 23, 10, 0, 0).toISOString(),
        durationMinutes: 60,
      }),
      appointment({
        id: "day-24-second",
        startsAt: new Date(2026, 11, 24, 11, 0, 0).toISOString(),
        durationMinutes: 30,
      }),
      appointment({
        id: "day-25-second",
        startsAt: new Date(2026, 11, 25, 12, 0, 0).toISOString(),
        durationMinutes: 750,
      }),
      appointment({
        id: "day-23-short",
        startsAt: new Date(2026, 11, 23, 12, 0, 0).toISOString(),
        durationMinutes: 5,
      }),
    ];
    listAppointmentsMock.mockResolvedValueOnce({ data: appointments, error: undefined });

    renderAppAt("/appointments");

    await screen.findByRole("columnheader", { name: "День" });
    const rows = summaryRows();
    expect(rows).toHaveLength(4);

    const expected = [
      { day: "вт, 22 дек.", count: "1", duration: "0 ч 30 мин" },
      { day: "ср, 23 дек.", count: "2", duration: "1 ч 05 мин" },
      { day: "чт, 24 дек.", count: "2", duration: "1 ч 00 мин" },
      { day: "пт, 25 дек.", count: "2", duration: "25 ч 00 мин" },
    ];
    rows.forEach((row, index) => {
      const cells = within(row).getAllByRole("cell");
      expect(cells.map((cell) => cell.textContent)).toEqual([
        expected[index].day,
        expected[index].count,
        expected[index].duration,
      ]);
    });
  });

  it("shows a loading skeleton while appointments are loading", () => {
    listAppointmentsMock.mockImplementation(() => new Promise<never>(() => {}));

    renderAppAt("/appointments");

    expect(screen.getByLabelText("Загрузка")).toBeInTheDocument();
  });

  it("shows an error state when appointments fail to load", async () => {
    listAppointmentsMock.mockResolvedValueOnce({
      data: undefined,
      error: { message: "boom" },
    });

    renderAppAt("/appointments");

    expect(await screen.findByText("Не удалось загрузить встречи")).toBeInTheDocument();
    expect(screen.getByText("Проверьте, что backend-сервер запущен")).toBeInTheDocument();
  });

  it("shows an empty state when there are no upcoming appointments", async () => {
    renderAppAt("/appointments");

    expect(await screen.findByText("Предстоящих встреч нет")).toBeInTheDocument();
    expect(screen.getByText("Когда гость запишется, встреча появится здесь")).toBeInTheDocument();
  });

  it("refetches the list when the window regains focus", async () => {
    listAppointmentsMock
      .mockResolvedValueOnce({ data: [appointment()], error: undefined })
      .mockResolvedValueOnce({
        data: [
          appointment({
            id: "appointment-2",
            startsAt: new Date(2026, 11, 23, 11, 0, 0).toISOString(),
            guestName: "Новый Гость",
            guestEmail: "new@example.com",
          }),
        ],
        error: undefined,
      });

    renderAppAt("/appointments");
    expect(await screen.findByText("Иван Петров")).toBeInTheDocument();

    act(() => {
      window.dispatchEvent(new Event("focus"));
    });

    expect(await screen.findByText("Новый Гость")).toBeInTheDocument();
    expect(screen.queryByText("Иван Петров")).not.toBeInTheDocument();
    expect(listAppointmentsMock).toHaveBeenCalledTimes(2);
    expect(listAppointmentsMock).toHaveBeenNthCalledWith(2, { query: { upcoming: true } });
  });

  it("refetches periodically so an appointment disappears when it starts", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    listAppointmentsMock
      .mockResolvedValueOnce({ data: [appointment()], error: undefined })
      .mockResolvedValueOnce({ data: [], error: undefined });

    renderAppAt("/appointments");
    expect(await screen.findByText("Иван Петров")).toBeInTheDocument();
    expect(screen.getByText("Предстоящих встреч:")).toHaveTextContent("Предстоящих встреч: 1");

    act(() => {
      vi.advanceTimersByTime(30_000);
    });

    expect(await screen.findByText("Предстоящих встреч нет")).toBeInTheDocument();
    expect(screen.queryByText("Иван Петров")).not.toBeInTheDocument();
    expect(listAppointmentsMock).toHaveBeenCalledTimes(2);
    expect(listAppointmentsMock).toHaveBeenNthCalledWith(2, { query: { upcoming: true } });
  });

  it("places the summary between the counter and main table with exact columns and no separate heading", async () => {
    listAppointmentsMock.mockResolvedValueOnce({ data: [appointment()], error: undefined });

    renderAppAt("/appointments");

    await screen.findByRole("columnheader", { name: "День" });

    const summary = summaryTable();
    const summaryHeaders = within(summary)
      .getAllByRole("columnheader")
      .map((cell) => cell.textContent);
    expect(summaryHeaders).toEqual(["День", "Встреч", "Общая продолжительность"]);

    const main = tableForColumnHeader("Когда");
    const counter = screen.getByText("Предстоящих встреч:");
    expect(counter.compareDocumentPosition(summary) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(summary.compareDocumentPosition(main) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.queryByRole("heading", { name: /сводк/i })).not.toBeInTheDocument();
    expect(screen.getAllByRole("heading")).toHaveLength(1);
  });

  it("groups an appointment by the local day it starts even if it crosses midnight", async () => {
    listAppointmentsMock.mockResolvedValueOnce({
      data: [
        appointment({
          id: "late-evening",
          startsAt: new Date(2026, 11, 22, 23, 45, 0).toISOString(),
          durationMinutes: 60,
        }),
      ],
      error: undefined,
    });

    renderAppAt("/appointments");

    await screen.findByRole("columnheader", { name: "День" });
    const rows = summaryRows();
    expect(rows).toHaveLength(1);
    expect(within(rows[0]).getAllByRole("cell").map((cell) => cell.textContent)).toEqual([
      "вт, 22 дек.",
      "1",
      "1 ч 00 мин",
    ]);
  });

  it("hides the summary while appointments are loading", () => {
    listAppointmentsMock.mockImplementation(() => new Promise<never>(() => {}));

    renderAppAt("/appointments");

    expect(screen.getByLabelText("Загрузка")).toBeInTheDocument();
    expect(screen.queryByRole("columnheader", { name: "День" })).not.toBeInTheDocument();
  });

  it("hides the summary when the initial load fails", async () => {
    listAppointmentsMock.mockResolvedValueOnce({
      data: undefined,
      error: { message: "boom" },
    });

    renderAppAt("/appointments");

    expect(await screen.findByText("Не удалось загрузить встречи")).toBeInTheDocument();
    expect(screen.queryByRole("columnheader", { name: "День" })).not.toBeInTheDocument();
  });

  it("hides the summary when there are no upcoming appointments", async () => {
    renderAppAt("/appointments");

    expect(await screen.findByText("Предстоящих встреч нет")).toBeInTheDocument();
    expect(screen.queryByRole("columnheader", { name: "День" })).not.toBeInTheDocument();
  });

  it("recomputes the daily summary when the window regains focus", async () => {
    listAppointmentsMock
      .mockResolvedValueOnce({ data: [appointment()], error: undefined })
      .mockResolvedValueOnce({
        data: [
          appointment({
            id: "focus-1",
            startsAt: new Date(2026, 11, 23, 11, 0, 0).toISOString(),
            durationMinutes: 45,
          }),
          appointment({
            id: "focus-2",
            startsAt: new Date(2026, 11, 23, 12, 0, 0).toISOString(),
            durationMinutes: 20,
          }),
        ],
        error: undefined,
      });

    renderAppAt("/appointments");
    await screen.findByRole("columnheader", { name: "День" });
    expect(within(summaryRows()[0]).getAllByRole("cell").map((cell) => cell.textContent)).toEqual([
      "вт, 22 дек.",
      "1",
      "0 ч 30 мин",
    ]);

    act(() => {
      window.dispatchEvent(new Event("focus"));
    });

    await waitFor(() => {
      const rows = summaryRows();
      expect(rows).toHaveLength(1);
      expect(within(rows[0]).getAllByRole("cell").map((cell) => cell.textContent)).toEqual([
        "ср, 23 дек.",
        "2",
        "1 ч 05 мин",
      ]);
    });
    expect(listAppointmentsMock).toHaveBeenCalledTimes(2);
  });

  it("recomputes the daily summary on the 30-second refresh timer", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    listAppointmentsMock
      .mockResolvedValueOnce({ data: [appointment()], error: undefined })
      .mockResolvedValueOnce({
        data: [
          appointment({
            id: "timer-1",
            startsAt: new Date(2026, 11, 24, 9, 0, 0).toISOString(),
            durationMinutes: 120,
          }),
        ],
        error: undefined,
      });

    renderAppAt("/appointments");
    await screen.findByRole("columnheader", { name: "День" });
    expect(within(summaryRows()[0]).getAllByRole("cell").map((cell) => cell.textContent)).toEqual([
      "вт, 22 дек.",
      "1",
      "0 ч 30 мин",
    ]);

    act(() => {
      vi.advanceTimersByTime(30_000);
    });

    await waitFor(() => {
      const rows = summaryRows();
      expect(rows).toHaveLength(1);
      expect(within(rows[0]).getAllByRole("cell").map((cell) => cell.textContent)).toEqual([
        "чт, 24 дек.",
        "1",
        "2 ч 00 мин",
      ]);
    });
    expect(listAppointmentsMock).toHaveBeenCalledTimes(2);
  });

  it("keeps the last loaded list and summary when a focus refresh returns an error", async () => {
    listAppointmentsMock
      .mockResolvedValueOnce({ data: [appointment()], error: undefined })
      .mockResolvedValueOnce({ data: undefined, error: { message: "boom" } });

    renderAppAt("/appointments");
    await screen.findByRole("columnheader", { name: "День" });

    act(() => {
      window.dispatchEvent(new Event("focus"));
    });

    await waitFor(() => expect(listAppointmentsMock).toHaveBeenCalledTimes(2));
    expect(screen.getByText("Иван Петров")).toBeInTheDocument();
    expect(screen.getByText("Предстоящих встреч:")).toHaveTextContent("Предстоящих встреч: 1");
    const rows = summaryRows();
    expect(rows).toHaveLength(1);
    expect(within(rows[0]).getAllByRole("cell").map((cell) => cell.textContent)).toEqual([
      "вт, 22 дек.",
      "1",
      "0 ч 30 мин",
    ]);
    expect(screen.queryByText("Не удалось загрузить встречи")).not.toBeInTheDocument();
  });

  it("keeps the last loaded list and summary when the timer refresh rejects", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    listAppointmentsMock
      .mockResolvedValueOnce({ data: [appointment()], error: undefined })
      .mockRejectedValueOnce(new Error("boom"));

    renderAppAt("/appointments");
    await screen.findByRole("columnheader", { name: "День" });

    act(() => {
      vi.advanceTimersByTime(30_000);
    });

    await waitFor(() => expect(listAppointmentsMock).toHaveBeenCalledTimes(2));
    expect(screen.getByText("Иван Петров")).toBeInTheDocument();
    const rows = summaryRows();
    expect(rows).toHaveLength(1);
    expect(within(rows[0]).getAllByRole("cell").map((cell) => cell.textContent)).toEqual([
      "вт, 22 дек.",
      "1",
      "0 ч 30 мин",
    ]);
  });
});

describe("Appointment list requests on existing routes", () => {
  it("requests all appointments without a filter on /admin", async () => {
    renderAppAt("/admin");

    expect(screen.getByRole("heading", { name: "Администрирование" })).toBeInTheDocument();
    await waitFor(() => expect(listAppointmentsMock).toHaveBeenCalledTimes(1));
    expect(listAppointmentsMock.mock.calls[0]).toEqual([]);
  });

  it("requests all appointments without a filter on /confirmation", async () => {
    const slotId = encodeURIComponent("type-1/2026-12-22T14:00:00Z");
    renderAppAt(`/confirmation?appointmentTypeId=type-1&date=2026-12-22&slotId=${slotId}`);

    expect(await screen.findByText("Запись не найдена")).toBeInTheDocument();
    await waitFor(() => expect(listAppointmentsMock).toHaveBeenCalledTimes(1));
    expect(listAppointmentsMock.mock.calls[0]).toEqual([]);
  });
});
