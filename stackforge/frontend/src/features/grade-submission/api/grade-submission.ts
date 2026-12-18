"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Submission } from "@/entities/submission";

// comment — обязателен на бэкенде при passed=false (см. submissions,
// Submission.Grade): без причины отклонение доходит студенту голым отказом.
export async function gradeSubmission(submissionId: number, passed: boolean, comment?: string): Promise<Submission> {
  const session = await requireSession();
  const submission = await coreApiFetch<Submission>(`/submissions/${submissionId}/grade`, {
    method: "PATCH",
    accessToken: session.accessToken,
    body: { passed, comment },
  });
  revalidatePath("/courses");
  revalidatePath("/");
  revalidatePath("/groups");
  return submission;
}
