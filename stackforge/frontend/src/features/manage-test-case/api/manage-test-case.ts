"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { TestCase } from "@/entities/task";

export interface TestCaseFormState {
  testCase?: TestCase;
  error?: string;
}

export async function createTestCase(
  taskId: number,
  _prevState: TestCaseFormState,
  formData: FormData,
): Promise<TestCaseFormState> {
  const input = String(formData.get("input") ?? "");
  const expectedOutput = String(formData.get("expected_output") ?? "");
  const hidden = formData.get("hidden") === "on";
  if (!expectedOutput) {
    return { error: "expected_output обязателен" };
  }

  const session = await requireSession();
  let testCase: TestCase;
  try {
    testCase = await coreApiFetch<TestCase>(`/tasks/${taskId}/test-cases`, {
      method: "POST",
      accessToken: session.accessToken,
      body: { input, expected_output: expectedOutput, hidden },
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось создать тест-кейс" };
  }
  revalidatePath(`/admin/tasks/${taskId}`);
  return { testCase };
}

export async function updateTestCase(
  testCaseId: number,
  taskId: number,
  _prevState: TestCaseFormState,
  formData: FormData,
): Promise<TestCaseFormState> {
  const input = String(formData.get("input") ?? "");
  const expectedOutput = String(formData.get("expected_output") ?? "");
  const hidden = formData.get("hidden") === "on";
  if (!expectedOutput) {
    return { error: "expected_output обязателен" };
  }

  const session = await requireSession();
  let testCase: TestCase;
  try {
    testCase = await coreApiFetch<TestCase>(`/test-cases/${testCaseId}`, {
      method: "PATCH",
      accessToken: session.accessToken,
      body: { input, expected_output: expectedOutput, hidden },
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось обновить тест-кейс" };
  }
  revalidatePath(`/admin/tasks/${taskId}`);
  return { testCase };
}

export async function deleteTestCase(testCaseId: number, taskId: number) {
  const session = await requireSession();
  await coreApiFetch(`/test-cases/${testCaseId}`, { method: "DELETE", accessToken: session.accessToken });
  revalidatePath(`/admin/tasks/${taskId}`);
}
