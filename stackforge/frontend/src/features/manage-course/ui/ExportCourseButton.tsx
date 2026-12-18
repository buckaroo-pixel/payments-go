"use client";

import { Download } from "lucide-react";
import { Button } from "@/shared/ui/button";

// ExportCourseButton — курс одним JSON-файлом (уроки, задачи, тест-кейсы,
// теги) для переноса на другой стенд или в резервную копию. Скачивание — не
// переход: файл отдаёт прокси /api/courses/{id}/export.
export function ExportCourseButton({ courseId }: { courseId: number }) {
  return (
    <Button variant="ghost" size="sm" asChild>
      <a href={`/api/courses/${courseId}/export`} download>
        <Download aria-hidden />
        Экспорт
      </a>
    </Button>
  );
}
