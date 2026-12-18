import { NextResponse } from "next/server";

// Health-check для балансировщика/оркестрации — сообщает, что процесс web жив.
export function GET() {
  return NextResponse.json({ status: "ok" });
}
