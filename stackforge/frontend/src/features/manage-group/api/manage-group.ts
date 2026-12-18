"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Group } from "@/entities/group";

// Результат действия, а не throw: текст ошибки из конверта core-api должен
// дойти до тоста как есть, а исключения из server action в проде Next
// заменяет обезличенным сообщением.
export interface GroupActionResult {
  error?: string;
}

export interface CreateGroupInput {
  name: string;
  institution: string;
  term: string;
  courseId: number;
  ownerId: number;
}

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error ? err.message : fallback;
}

// createGroup — только admin (роль проверяет core-api). Возвращает id
// нового потока — клиент открывает его экран, там дальше состав.
export async function createGroup(input: CreateGroupInput): Promise<GroupActionResult & { id?: number }> {
  const session = await requireSession();
  let group: Group;
  try {
    group = await coreApiFetch<Group>("/groups", {
      method: "POST",
      accessToken: session.accessToken,
      body: {
        name: input.name.trim(),
        institution: input.institution.trim(),
        term: input.term.trim(),
        course_id: input.courseId,
        owner_id: input.ownerId,
      },
    });
  } catch (err) {
    return { error: errorText(err, "не удалось создать поток") };
  }
  revalidatePath("/groups");
  revalidatePath("/admin");
  return { id: group.id };
}

// deleteGroup — только admin. Успех уводит на список потоков: экрана
// удалённого потока больше нет.
export async function deleteGroup(groupId: number): Promise<GroupActionResult> {
  const session = await requireSession();
  try {
    await coreApiFetch<undefined>(`/groups/${groupId}`, { method: "DELETE", accessToken: session.accessToken });
  } catch (err) {
    return { error: errorText(err, "не удалось удалить поток") };
  }
  revalidatePath("/groups");
  revalidatePath("/admin");
  redirect("/groups");
}

// changeGroupOwner — передать поток другому преподавателю, только admin.
export async function changeGroupOwner(groupId: number, ownerId: number): Promise<GroupActionResult> {
  const session = await requireSession();
  try {
    await coreApiFetch<Group>(`/groups/${groupId}/owner`, {
      method: "PATCH",
      accessToken: session.accessToken,
      body: { owner_id: ownerId },
    });
  } catch (err) {
    return { error: errorText(err, "не удалось сменить преподавателя") };
  }
  revalidatePath(`/groups/${groupId}`);
  revalidatePath("/groups");
  return {};
}

// addGroupMember — владелец потока или admin; бэкенд заодно записывает
// студента на курс потока, если записи ещё не было.
export async function addGroupMember(groupId: number, userId: number): Promise<GroupActionResult> {
  const session = await requireSession();
  try {
    await coreApiFetch<undefined>(`/groups/${groupId}/members`, {
      method: "POST",
      accessToken: session.accessToken,
      body: { user_id: userId },
    });
  } catch (err) {
    return { error: errorText(err, "не удалось добавить студента") };
  }
  revalidatePath(`/groups/${groupId}`);
  return {};
}

// removeGroupMember — владелец потока или admin. С курса не отчисляет:
// прогресс студента по курсу остаётся.
export async function removeGroupMember(groupId: number, userId: number): Promise<GroupActionResult> {
  const session = await requireSession();
  try {
    await coreApiFetch<undefined>(`/groups/${groupId}/members/${userId}`, {
      method: "DELETE",
      accessToken: session.accessToken,
    });
  } catch (err) {
    return { error: errorText(err, "не удалось убрать студента") };
  }
  revalidatePath(`/groups/${groupId}`);
  return {};
}
