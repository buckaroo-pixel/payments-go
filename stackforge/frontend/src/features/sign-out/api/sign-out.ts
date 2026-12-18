"use server";

import { signOut } from "@/auth";

// Выход: Auth.js удаляет сессию, refresh-токен гасится в core-api в
// events.signOut (src/auth.ts).
export async function signOutAction() {
  await signOut({ redirectTo: "/login" });
}
