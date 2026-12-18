"use client";

import { useTransition } from "react";
import { toast } from "sonner";
import { setDemoRequestState } from "../api/set-state";
import { DEMO_REQUEST_STATES, demoRequestStateLabel, type DemoRequestState } from "@/entities/demo-request/model/types";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";

// Статусы только вперёд: назад из списка не выбрать — как проверяет core-api.
const ORDER: Record<DemoRequestState, number> = { new: 0, in_progress: 1, closed: 2 };

export function DemoRequestStateSelect({ id, state }: { id: number; state: DemoRequestState }) {
  const [pending, startTransition] = useTransition();
  return (
    <Select
      value={state}
      disabled={pending || state === "closed"}
      onValueChange={(next) =>
        startTransition(async () => {
          const res = await setDemoRequestState(id, next);
          if (res.error) toast.error(res.error);
        })
      }
    >
      <SelectTrigger size="sm" className="w-36 font-mono text-[12px]">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {DEMO_REQUEST_STATES.map((s) => (
          <SelectItem key={s} value={s} disabled={ORDER[s] < ORDER[state]} className="font-mono text-[12px]">
            {demoRequestStateLabel[s]}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
