"use client";

import { taskTypeLabel } from "@/entities/task/model/types";
import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { Search } from "lucide-react";
import type { SearchResults } from "@/entities/search";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

type Status = "idle" | "loading" | "error" | "done";

const MIN_LEN = 2;

// Поиск по курсам и задачам. Что можно увидеть, решает бэкенд (черновики и
// непроверенные задачи студенту не отдаются) — здесь только показ.
export function GlobalSearch() {
  const [q, setQ] = useState("");
  const [open, setOpen] = useState(false);
  const [status, setStatus] = useState<Status>("idle");
  const [results, setResults] = useState<SearchResults | null>(null);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (q.trim().length < MIN_LEN) return;
    const ctrl = new AbortController();
    const timer = setTimeout(async () => {
      setStatus("loading");
      try {
        const res = await fetch(`/api/search?q=${encodeURIComponent(q.trim())}`, { signal: ctrl.signal });
        if (!res.ok) throw new Error();
        setResults(await res.json());
        setStatus("done");
      } catch {
        if (!ctrl.signal.aborted) setStatus("error");
      }
    }, 250);
    return () => {
      clearTimeout(timer);
      ctrl.abort();
    };
  }, [q]);

  useEffect(() => {
    function onDown(e: MouseEvent) {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, []);

  const active = q.trim().length >= MIN_LEN;
  const empty = status === "done" && results && results.courses.length === 0 && results.tasks.length === 0;
  const close = () => setOpen(false);

  return (
    <div ref={box} className="relative hidden w-64 xl:block">
      <Label htmlFor="global-search" className="sr-only">
        Поиск
      </Label>
      <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
      <Input
        id="global-search"
        type="search"
        autoComplete="off"
        placeholder="Поиск курсов и задач"
        value={q}
        onChange={(e) => {
          setQ(e.target.value);
          setOpen(true);
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={(e) => e.key === "Escape" && close()}
        className="h-9 border-border bg-muted pl-9 font-sans text-[13.5px] placeholder:text-muted-foreground"
      />
      {open && active && (
        <div className="absolute left-0 right-0 top-[calc(100%+4px)] z-40 max-h-96 overflow-auto rounded-md border bg-card">
          {status === "loading" && <p className="px-3 py-3 font-mono text-[12px] text-muted-foreground">ищем…</p>}
          {status === "error" && <p className="px-3 py-3 text-[13px] text-destructive">Поиск сейчас недоступен — попробуйте ещё раз.</p>}
          {empty && <p className="px-3 py-3 text-[13px] text-muted-foreground">Ничего не нашлось по «{q.trim()}».</p>}
          {status === "done" && results && results.courses.length > 0 && (
            <Group label="курсы">
              {results.courses.map((c) => (
                <Row key={c.id} href={`/courses/${c.id}`} title={c.title} meta={c.state === "draft" ? "черновик" : undefined} onPick={close} />
              ))}
            </Group>
          )}
          {status === "done" && results && results.tasks.length > 0 && (
            <Group label="задачи">
              {results.tasks.map((t) => (
                <Row
                  key={t.id}
                  href={t.course_id ? `/courses/${t.course_id}/tasks/${t.id}` : `/missions/${t.id}`}
                  title={t.title}
                  meta={taskTypeLabel[t.type]}
                  onPick={close}
                />
              ))}
            </Group>
          )}
        </div>
      )}
    </div>
  );
}

function Group({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="border-b last:border-b-0">
      <span className="block px-3 pb-1 pt-2.5 font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">{label}</span>
      {children}
    </div>
  );
}

function Row({ href, title, meta, onPick }: { href: string; title: string; meta?: string; onPick: () => void }) {
  return (
    <Link href={href} onClick={onPick} className="flex items-center justify-between gap-3 px-3 py-2 text-[13.5px] hover:bg-muted">
      <span className="min-w-0 truncate">{title}</span>
      {meta && <span className="shrink-0 font-mono text-[11px] text-muted-foreground">{meta}</span>}
    </Link>
  );
}
