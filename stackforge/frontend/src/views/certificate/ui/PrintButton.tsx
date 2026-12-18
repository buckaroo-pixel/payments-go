"use client";

import { Printer } from "lucide-react";
import { Button } from "@/shared/ui/button";

// PrintButton — диалог печати браузера: оттуда сертификат печатается или
// сохраняется в PDF («Печать → Сохранить как PDF»). Оформление для печати —
// в globals.css (@media print).
export function PrintButton() {
  return (
    <Button type="button" onClick={() => window.print()}>
      <Printer aria-hidden />
      Распечатать или сохранить в PDF
    </Button>
  );
}
