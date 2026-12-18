"use client";

import { useCallback, useEffect, useState } from "react";

const HEARTBEAT_MS = 5_000;

export function useDuelPresence(duelId: number, active: boolean, warnOnLeave: boolean) {
  const [connected, setConnected] = useState(true);

  const heartbeat = useCallback(async (present = true) => {
    try {
      const response = await fetch(`/api/duels/${duelId}/presence`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ present }),
        keepalive: true,
      });
      setConnected(response.ok);
      return response.ok;
    } catch {
      setConnected(false);
      return false;
    }
  }, [duelId]);

  useEffect(() => {
    if (!active) return;
    const initial = window.setTimeout(() => void heartbeat(), 0);
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") void heartbeat();
    }, HEARTBEAT_MS);
    const onVisible = () => {
      if (document.visibilityState === "visible") void heartbeat();
    };
    const onPageHide = () => {
      const body = new Blob([JSON.stringify({ present: false })], { type: "application/json" });
      navigator.sendBeacon(`/api/duels/${duelId}/presence`, body);
    };
    document.addEventListener("visibilitychange", onVisible);
    window.addEventListener("pagehide", onPageHide);
    return () => {
      window.clearTimeout(initial);
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisible);
      window.removeEventListener("pagehide", onPageHide);
    };
  }, [active, duelId, heartbeat]);

  useEffect(() => {
    if (!warnOnLeave) return;
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    const protectInternalLink = (event: MouseEvent) => {
      const target = event.target;
      if (!(target instanceof Element)) return;
      const link = target.closest("a[href]");
      if (!(link instanceof HTMLAnchorElement) || link.target === "_blank" || link.hasAttribute("download")) return;
      const destination = new URL(link.href, window.location.href);
      if (destination.origin !== window.location.origin || destination.href === window.location.href) return;
      if (window.confirm("Дуэль ещё идёт. Покинуть комнату? Вернуться можно до окончания таймера.")) return;
      event.preventDefault();
      event.stopPropagation();
    };
    window.addEventListener("beforeunload", warn);
    document.addEventListener("click", protectInternalLink, true);
    return () => {
      window.removeEventListener("beforeunload", warn);
      document.removeEventListener("click", protectInternalLink, true);
    };
  }, [warnOnLeave]);

  return { connected, setConnected };
}
