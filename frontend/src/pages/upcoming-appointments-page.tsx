import { useEffect, useState } from "react";

import { listAppointments } from "@/api/gen";
import type { Appointment } from "@/api/gen";
import {
  formatShortDay,
  formatSlotInterval,
  timezoneLabel,
  toUrlDate,
} from "@/lib/booking-dates";

const REFETCH_INTERVAL_MS = 30_000;

function sortByStart(appointments: Appointment[]): Appointment[] {
  return [...appointments].sort(
    (left, right) => new Date(left.startsAt).getTime() - new Date(right.startsAt).getTime(),
  );
}

interface DailySummary {
  day: Date;
  count: number;
  totalMinutes: number;
}

function summarizeByDay(appointments: Appointment[]): DailySummary[] {
  const byDay = new Map<string, DailySummary>();
  for (const appointment of appointments) {
    const startsAt = new Date(appointment.startsAt);
    const day = new Date(startsAt.getFullYear(), startsAt.getMonth(), startsAt.getDate());
    const key = toUrlDate(day);
    const existing = byDay.get(key);
    if (existing) {
      existing.count += 1;
      existing.totalMinutes += appointment.durationMinutes;
    } else {
      byDay.set(key, { day, count: 1, totalMinutes: appointment.durationMinutes });
    }
  }
  return [...byDay.entries()]
    .sort(([leftKey], [rightKey]) => leftKey.localeCompare(rightKey))
    .map(([, summary]) => summary);
}

function formatTotalDuration(totalMinutes: number): string {
  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  return `${hours} ч ${String(minutes).padStart(2, "0")} мин`;
}

function SkeletonBar({ className }: { className: string }) {
  return <div className={`animate-pulse rounded-md bg-muted ${className}`} />;
}

// Owner's upcoming appointments page: a flat chronological table of
// appointments that have not started yet, in the browser timezone.
export function UpcomingAppointmentsPage() {
  const [appointments, setAppointments] = useState<Appointment[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);

  useEffect(() => {
    let cancelled = false;

    async function loadInitial() {
      try {
        const { data, error } = await listAppointments({ query: { upcoming: true } });
        if (cancelled) {
          return;
        }
        if (error) {
          setLoadError(true);
          setLoading(false);
          return;
        }
        setLoadError(false);
        setAppointments(sortByStart(data ?? []));
        setLoading(false);
      } catch {
        if (!cancelled) {
          setLoadError(true);
          setLoading(false);
        }
      }
    }

    async function refresh() {
      try {
        const { data, error } = await listAppointments({ query: { upcoming: true } });
        if (cancelled || error) {
          return;
        }
        setLoadError(false);
        setAppointments(sortByStart(data ?? []));
        setLoading(false);
      } catch {
        // Background refresh errors keep the last loaded list.
      }
    }

    void loadInitial();
    const interval = window.setInterval(() => {
      void refresh();
    }, REFETCH_INTERVAL_MS);
    function handleFocus() {
      void refresh();
    }
    window.addEventListener("focus", handleFocus);

    return () => {
      cancelled = true;
      window.clearInterval(interval);
      window.removeEventListener("focus", handleFocus);
    };
  }, []);

  return (
    <section className="space-y-6">
      <div className="space-y-1">
        <h1 className="text-2xl font-semibold tracking-tight">Предстоящие встречи</h1>
        <p className="text-sm text-muted-foreground">
          Только встречи, которые ещё не начались · {timezoneLabel()}
        </p>
      </div>

      {loading ? (
        <div
          className="space-y-3 rounded-xl px-4 py-4 ring-1 ring-foreground/10"
          aria-label="Загрузка"
        >
          {[0, 1, 2].map((row) => (
            <div key={row} className="flex items-center gap-8">
              <SkeletonBar className="h-4 w-28" />
              <SkeletonBar className="h-4 w-32" />
              <SkeletonBar className="h-4 w-36" />
              <SkeletonBar className="h-4 flex-1" />
              <SkeletonBar className="h-4 w-16" />
            </div>
          ))}
        </div>
      ) : loadError ? (
        <div className="rounded-xl px-4 py-4 text-sm ring-1 ring-foreground/10">
          <p className="font-medium">Не удалось загрузить встречи</p>
          <p className="text-muted-foreground">Проверьте, что backend-сервер запущен</p>
        </div>
      ) : appointments.length === 0 ? (
        <div className="rounded-xl px-4 py-12 text-center text-sm ring-1 ring-foreground/10">
          <p className="font-medium">Предстоящих встреч нет</p>
          <p className="mt-1 text-muted-foreground">
            Когда гость запишется, встреча появится здесь
          </p>
        </div>
      ) : (
        <div className="space-y-3">
          <p className="text-sm text-muted-foreground">
            Предстоящих встреч:{" "}
            <span className="font-medium tabular-nums text-foreground">{appointments.length}</span>
          </p>
          <div className="overflow-x-auto rounded-xl ring-1 ring-foreground/10">
            <table className="w-full text-left text-sm">
              <thead className="bg-muted/60 text-xs uppercase tracking-wide text-muted-foreground">
                <tr>
                  <th className="px-4 py-2.5 font-medium">День</th>
                  <th className="px-4 py-2.5 text-right font-medium">Встреч</th>
                  <th className="px-4 py-2.5 text-right font-medium">Общая продолжительность</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {summarizeByDay(appointments).map((summary) => (
                  <tr key={summary.day.getTime()} className="hover:bg-muted/40">
                    <td className="whitespace-nowrap px-4 py-3 font-medium tabular-nums">
                      {formatShortDay(summary.day)}
                    </td>
                    <td className="px-4 py-3 text-right tabular-nums">{summary.count}</td>
                    <td className="px-4 py-3 text-right tabular-nums">
                      {formatTotalDuration(summary.totalMinutes)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="overflow-x-auto rounded-xl ring-1 ring-foreground/10">
            <table className="w-full text-left text-sm">
              <thead className="bg-muted/60 text-xs uppercase tracking-wide text-muted-foreground">
                <tr>
                  <th className="px-4 py-2.5 font-medium">Когда</th>
                  <th className="px-4 py-2.5 font-medium">Тип встречи</th>
                  <th className="px-4 py-2.5 font-medium">Гость</th>
                  <th className="px-4 py-2.5 font-medium">Email</th>
                  <th className="px-4 py-2.5 text-right font-medium">Длительность</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {appointments.map((appointment) => (
                  <tr key={appointment.id} className="hover:bg-muted/40">
                    <td className="whitespace-nowrap px-4 py-3">
                      <div className="font-medium tabular-nums">
                        {formatSlotInterval(appointment.startsAt, appointment.durationMinutes)}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        {formatShortDay(new Date(appointment.startsAt))}
                      </div>
                    </td>
                    <td className="px-4 py-3">{appointment.appointmentTypeName}</td>
                    <td className="px-4 py-3 font-medium">{appointment.guestName}</td>
                    <td className="px-4 py-3 text-muted-foreground">{appointment.guestEmail}</td>
                    <td className="px-4 py-3 text-right tabular-nums">
                      {appointment.durationMinutes} мин
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </section>
  );
}
