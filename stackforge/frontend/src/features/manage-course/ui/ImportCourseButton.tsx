"use client";

import { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Upload } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";

interface ExportDoc {
  format?: string;
  course?: { slug?: string; title?: string };
  lessons?: { tasks?: unknown[] }[];
  tasks?: unknown[];
}

interface Picked {
  doc: ExportDoc;
  slug: string;
  title: string;
}

// ImportCourseButton — курс из файла экспорта (см. ExportCourseButton). Файл
// читается в браузере; перед созданием показывается состав и можно сменить
// название и slug (на том же стенде slug исходного курса уже занят). Курс
// создаётся черновиком, как копия.
export function ImportCourseButton() {
  const router = useRouter();
  const input = useRef<HTMLInputElement>(null);
  const [picked, setPicked] = useState<Picked | null>(null);
  const [pending, setPending] = useState(false);

  async function onFile(file: File | undefined) {
    if (input.current) input.current.value = "";
    if (!file) return;
    try {
      const doc = JSON.parse(await file.text()) as ExportDoc;
      if (doc.format !== "stackforge.course" || !doc.course) throw new Error("не экспорт курса");
      setPicked({ doc, slug: doc.course.slug ?? "", title: doc.course.title ?? "" });
    } catch {
      toast.error("Файл не похож на экспорт курса StackForge");
    }
  }

  async function submit() {
    if (!picked) return;
    setPending(true);
    try {
      const res = await fetch("/api/admin/courses/import", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...picked.doc, override: { title: picked.title.trim(), slug: picked.slug.trim() } }),
      });
      const data = (await res.json().catch(() => null)) as { error?: string; course?: { id: number }; unverified_tasks?: number } | null;
      if (!res.ok || !data?.course) {
        toast.error(data?.error ?? "Не удалось импортировать курс");
        return;
      }
      toast.success("Курс импортирован черновиком");
      setPicked(null);
      router.push(`/admin/courses/${data.course.id}?copied=${data.unverified_tasks ?? 0}`);
    } catch {
      toast.error("Нет связи с сервером — повторите");
    } finally {
      setPending(false);
    }
  }

  const lessons = picked?.doc.lessons ?? [];
  const tasks = lessons.reduce((n, l) => n + (l.tasks?.length ?? 0), 0) + (picked?.doc.tasks?.length ?? 0);

  return (
    <>
      <input
        ref={input}
        type="file"
        accept=".json,application/json"
        className="sr-only"
        tabIndex={-1}
        onChange={(e) => onFile(e.target.files?.[0])}
      />
      <Button type="button" variant="outline" className="h-9 shrink-0 gap-1.5 text-[13px]" onClick={() => input.current?.click()}>
        <Upload className="size-4" aria-hidden />
        Импорт
      </Button>
      <Dialog open={picked !== null} onOpenChange={(open) => !open && !pending && setPicked(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Импорт курса</DialogTitle>
            <DialogDescription>
              Уроков: {lessons.length}, задач: {tasks}. Курс появится черновиком; задачи с автопроверкой понадобится проверить контрольными прогонами.
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-3">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="import-title">Название</Label>
              <Input id="import-title" value={picked?.title ?? ""} onChange={(e) => setPicked((p) => p && { ...p, title: e.target.value })} />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="import-slug">Slug</Label>
              <Input id="import-slug" value={picked?.slug ?? ""} onChange={(e) => setPicked((p) => p && { ...p, slug: e.target.value })} />
            </div>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" disabled={pending} onClick={() => setPicked(null)}>
              Отмена
            </Button>
            <Button type="button" disabled={pending || !picked?.title.trim() || !picked?.slug.trim()} onClick={submit}>
              {pending ? "Импортируем…" : "Импортировать"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
