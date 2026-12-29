"use client";
import { useState, useEffect } from "react";
type Span = {
  Trace: string;
  ID: string;
  Parent: string;
  Service: string;
  Name: string;
  Start: number;
  Ms: number;
  Failed: boolean;
};
const ms = (n: number) => n.toFixed(1) + " ms";
function analyze(spans: Span[]) {
  const start = Math.min(...spans.map((s) => s.Start));
  return {
    spans,
    start,
    id: spans[0].Trace,
    failed: spans.some((s) => s.Failed),
    duration: Math.max(...spans.map((s) => s.Start + s.Ms)) - start,
  };
}
function self(s: Span, list: Span[]) {
  let end = s.Start,
    covered = 0;
  for (const c of list
    .filter((c) => c.Parent === s.ID)
    .sort((a, b) => a.Start - b.Start)) {
    const stop = Math.min(c.Start + c.Ms, s.Start + s.Ms);
    covered += Math.max(0, stop - Math.max(end, c.Start));
    end = Math.max(end, stop);
  }
  return Math.max(0, s.Ms - covered);
}
export default function Home() {
  const [data, set] = useState<Span[]>([]),
    [live, status] = useState("Connecting"),
    [id, pick] = useState(""),
    [q, search] = useState(""),
    [limit, threshold] = useState(500),
    [only, toggle] = useState(false);
  useEffect(() => {
    let active = true;
    async function refresh() {
      try {
        const res = await fetch("/api/spans", {
          signal: AbortSignal.timeout(4000),
        });
        if (!res.ok) throw Error();
        const batch = await res.json();
        if (active) {
          set(batch);
          status("Live");
        }
      } catch {
        if (active) status("Offline");
      }
    }
    refresh();
    const i = setInterval(refresh, 5000);
    return () => {
      active = false;
      clearInterval(i);
    };
  }, []);
  const groups = new Map<string, Span[]>();
  for (const s of data) {
    if (!groups.has(s.Trace)) groups.set(s.Trace, []);
    groups.get(s.Trace)!.push(s);
  }
  const all = Array.from(groups.values(), analyze).sort(
    (a, b) => b.start - a.start,
  );
  const times = all.map((t) => t.duration).sort((a, b) => a - b);
  const alert = (t: (typeof all)[number]) => t.failed || t.duration >= limit;
  const filtered = all.filter(
    (t) =>
      (!only || alert(t)) &&
      t.spans.some((s) =>
        [s.Name, s.Service, s.Trace]
          .join(" ")
          .toLowerCase()
          .includes(q.toLowerCase()),
      ),
  );
  const t = filtered.find((x) => x.id === id) || filtered[0];
  const list = t ? [...t.spans].sort((a, b) => a.Start - b.Start) : [];
  const edges = new Set<string>();
  for (const s of list) {
    const p = list.find((x) => x.ID === s.Parent);
    if (p && p.Service !== s.Service) edges.add(p.Service + " → " + s.Service);
  }
  const ranking = list
    .map((s) => {
      const samples = all
        .filter((x) => x.id !== t.id && !x.failed)
        .flatMap((x) =>
          x.spans
            .filter((y) => y.Service === s.Service && y.Name === s.Name)
            .map((y) => self(y, x.spans)),
        );
      const value = self(s, list);
      const neighbors = samples
        .sort((a, b) => Math.abs(value - a) - Math.abs(value - b))
        .slice(0, 5);
      const delta =
        neighbors.length === 5
          ? value - neighbors.reduce((a, b) => a + b, 0) / 5
          : 0;
      return { s, value, delta };
    })
    .sort(
      (a, b) =>
        Number(b.s.Failed) - Number(a.s.Failed) ||
        b.delta - a.delta ||
        b.value - a.value,
    );
  const lead = ranking[0];
  return (
    <main className="mx-auto max-w-7xl p-5 md:p-10">
      <header className="flex items-center justify-between">
        <strong>
          <b>◩</b> TraceFlow
        </strong>
        <small>● {live} · 5s</small>
      </header>
      <h1>Trace explorer</h1>
      <section className="grid grid-cols-2 md:grid-cols-4 gap-3">
        {[
          ["Recent traces", all.length],
          [
            "P95 latency",
            times.length ? ms(times[Math.ceil(times.length * 0.95) - 1]) : "—",
          ],
          [
            "Failed traces",
            all.length
              ? (
                  (100 * all.filter((t) => t.failed).length) /
                  all.length
                ).toFixed(1) + "%"
              : "—",
          ],
          ["Alerts", all.filter(alert).length],
        ].map(([label, n]) => (
          <article key={label}>
            <small>{label}</small>
            <h2>{n}</h2>
          </article>
        ))}
      </section>
      <div className="my-5 flex flex-wrap gap-4 items-center">
        <input
          className="grow"
          aria-label="Search"
          placeholder="Find a service, operation or trace ID"
          value={q}
          onChange={(e) => search(e.target.value)}
        />
        <label>
          Alert at{" "}
          <input
            className="w-24"
            type="number"
            min="1"
            value={limit}
            onChange={(e) => threshold(Math.max(1, +e.target.value))}
          />{" "}
          ms
        </label>
        <label>
          <input
            type="checkbox"
            checked={only}
            onChange={() => toggle(!only)}
          />{" "}
          Alerts only
        </label>
      </div>
      {!t ? (
        <article>
          {live === "Offline"
            ? "Collector unavailable. Check port 8090."
            : data.length
              ? "No matching traces."
              : "Waiting for spans. Run go run ./cmd/demo to send sample traffic."}
        </article>
      ) : (
        <div className="grid gap-4 lg:grid-cols-[340px_1fr]">
          <article className="max-h-[560px] overflow-auto">
            <small>Requests · {filtered.length}</small>
            {filtered.map((x) => (
              <button
                key={x.id}
                aria-pressed={t === x}
                onClick={() => pick(x.id)}
              >
                <div className="flex justify-between">
                  <span>{x.spans[0].Name}</span>
                  <em className={alert(x) ? "warn" : ""}>{ms(x.duration)}</em>
                </div>
                <code>
                  {x.id.slice(0, 10)} · {new Date(x.start).toLocaleTimeString()}{" "}
                  {x.failed ? " · Error" : ""}
                </code>
              </button>
            ))}
          </article>
          <article className="min-w-0">
            <small>Waterfall · {ms(t.duration)}</small>
            <h3>{list[0].Name}</h3>
            <code>{t.id}</code>
            <div className="my-6">
              {list.map((s, i) => (
                <div
                  className="grid grid-cols-[32%_1fr_80px] gap-3 items-center py-3 border-b border-slate-800"
                  key={i}
                >
                  <div>
                    {s.Service}
                    <code>{s.Name}</code>
                  </div>
                  <div className="rail">
                    <div
                      style={{
                        background: s.Failed ? "#ff947a" : "#53e1c0",
                        marginLeft:
                          ((s.Start - t.start) / Math.max(t.duration, 0.001)) *
                            100 +
                          "%",
                        width: (s.Ms / Math.max(t.duration, 0.001)) * 100 + "%",
                      }}
                    />
                  </div>
                  <code>{ms(s.Ms)}</code>
                </div>
              ))}
            </div>
            <small>Service map</small>
            <div className="my-3 flex flex-wrap gap-2">
              {Array.from(edges).map((e) => (
                <span className="edge" key={e}>
                  {e}
                </span>
              ))}
              {!edges.size && "No connected services"}
            </div>
            <aside>
              <small>Investigation hint</small>
              <p>
                {lead.s.Service} · {lead.s.Name}{" "}
                {lead.s.Failed
                  ? "reported an error."
                  : "is a candidate for review."}{" "}
                Self time {ms(lead.value)}.{" "}
                {lead.delta > 1
                  ? "Exceeds its five nearest successful samples by " +
                    ms(lead.delta) +
                    "."
                  : "No clear slowdown against available samples."}
              </p>
            </aside>
          </article>
        </div>
      )}
    </main>
  );
}
