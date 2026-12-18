"use client";

import { useEffect, useRef, useState, useTransition } from "react";
import Link from "next/link";
import type { Order } from "@/entities/order";
import { Button } from "@/shared/ui/button";
import { completeDevPayment } from "../api/buy-course";

export function DevCheckout({ order, title, paymentOrigin }: { order: Order; title: string; paymentOrigin?: string }) {
  const frame = useRef<HTMLIFrameElement>(null);
  const [paid, setPaid] = useState(false);
  const [payment, setPayment] = useState("");
  const [error, setError] = useState("");
  const [pending, start] = useTransition();
  const origin = paymentOrigin || process.env.NEXT_PUBLIC_PAYMENTS_URL || "http://localhost:18310";
  const query = new URLSearchParams({sfOrder: String(order.id), amount: String(order.amount_rub), title});

  useEffect(() => {
    function receive(event: MessageEvent) {
      if (event.origin !== origin || event.source !== frame.current?.contentWindow) return;
      if (event.data?.type === "sf-success" && typeof event.data.id === "string") {
        setPayment(event.data.id);
        start(async () => {
          const result = await completeDevPayment(order.course_id, order.id, event.data.id);
          if (result.error) setError(result.error);
          else setPaid(true);
        });
      }
    }
    window.addEventListener("message", receive);
    return () => window.removeEventListener("message", receive);
  }, [origin, order.course_id, order.id]);

  return (
    <section className="mx-auto max-w-5xl py-5">
      <Link href={"/courses/" + order.course_id} className="text-sm text-muted-foreground hover:text-brand">← Вернуться к курсу</Link>
      <h1 className="mt-4 font-mono text-2xl font-bold">{title}</h1>
      <p className="my-2 text-sm text-muted-foreground">Демо · Деньги не списываются. Используйте тестовые данные. Код появится на экране.</p>
      {payment && (
        <div className="sticky top-2 z-10 rounded-lg border bg-card p-3 text-center">
          {paid ? <Link className="font-bold text-brand" href={"/courses/" + order.course_id + "?paid=1"}>Оплата прошла · Открыть курс →</Link> : <Button disabled={pending} onClick={() => start(async () => {
            const result = await completeDevPayment(order.course_id, order.id, payment);
            if (result.error) setError(result.error);
            else { setPaid(true); setError(""); }
          })}>{pending ? "Проверяем оплату…" : "Проверить оплату"}</Button>}
          {error && <p role="alert">{error}</p>}
        </div>
      )}
      <iframe referrerPolicy="origin" ref={frame} title="Оплата курса" className="h-[85dvh] w-full border-0" src={origin + "/course?" + query} />
    </section>
  );
}
