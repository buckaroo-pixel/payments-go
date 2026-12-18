"use client";

import { Download } from "lucide-react";
import { Button } from "@/shared/ui/button";

// DownloadJournalButton — ведомость потока в CSV для деканата (открывается
// в Excel). Даты зачёта — в часовом поясе браузера преподавателя: пояс
// известен только на клиенте, поэтому адрес собирается по нажатию.
export function DownloadJournalButton({ groupId }: { groupId: number }) {
  function download() {
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    // Скачивание файла, не переход: временная ссылка с download.
    const a = document.createElement("a");
    a.href = `/api/groups/${groupId}/journal?tz=${encodeURIComponent(tz)}`;
    a.download = "";
    a.click();
  }
  return (
    <Button variant="outline" onClick={download} className="gap-1.5">
      <Download />
      Скачать ведомость
    </Button>
  );
}
