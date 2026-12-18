"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";

// Вызывается напрямую из startTransition (не через useActionState/<form
// action>) — диалог должен закрыться сразу после успеха, а useEffect,
// реагирующий на смену state useActionState, синхронно зовущий setState,
// ловит react-hooks/set-state-in-effect (см. GradeActions — тот же приём).
// Ответа у студента нет — эта функция только доставляет.
export async function sendTeacherNote(groupId: number, studentId: number, text: string): Promise<void> {
  const session = await requireSession();
  await coreApiFetch<undefined>(`/groups/${groupId}/members/${studentId}/notes`, {
    method: "POST",
    accessToken: session.accessToken,
    body: { text },
  });
  revalidatePath("/groups");
}
