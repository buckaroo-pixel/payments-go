"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";

export async function createCourseRequest(groupId: number, text: string): Promise<void> {
  const session = await requireSession();
  await coreApiFetch<undefined>(`/groups/${groupId}/course-requests`, { method: "POST", accessToken: session.accessToken, body: { text } });
  revalidatePath(`/groups/${groupId}`);
  revalidatePath("/admin");
}

async function transition(id: number, action: "claim" | "close"): Promise<void> {
  const session = await requireSession();
  await coreApiFetch<undefined>(`/admin/course-requests/${id}/${action}`, { method: "POST", accessToken: session.accessToken });
  revalidatePath("/admin");
  revalidatePath("/groups");
}

export async function claimCourseRequest(id: number): Promise<void> {
  await transition(id, "claim");
}

export async function closeCourseRequest(id: number): Promise<void> {
  await transition(id, "close");
}
