"use client";

import { useEffect, useRef, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";

// Простой протокол поверх WebSocket (мост WS<->PTY — orchestrator, см.
// internal/httpapi/terminal.go):
//   - binaryType "arraybuffer";
//   - бинарные фреймы в обе стороны — сырой ввод/вывод терминала, без
//     обёрток;
//   - текстовые фреймы — только control-сообщения, сейчас единственное:
//     resize, JSON {type:"resize", cols, rows};
//   - начальный размер терминала передаётся query-параметрами прямо в URL
//     (fitAddon.fit() к моменту коннекта уже отработал) — отдельного
//     хендшейка первым сообщением не нужно, аутентификация тоже не через
//     WS-сообщение (см. ticket в URL, проверяется на уровне nginx
//     auth_request до того, как соединение вообще дойдёт до orchestrator).
//
// Обрыв связи не конец сессии: шелл живёт на сервере (orchestrator держит его
// и недавний вывод), поэтому при неожиданном закрытии браузер переподключается
// сам — с растущей паузой, до RECONNECT_ATTEMPTS попыток. Не переподключаемся,
// если шелл завершён (код 1000, пользователь вышел) или терминал открыли в
// другой вкладке (код 4001) — иначе вкладки отбирали бы его друг у друга.
export type TerminalStatus = "connecting" | "reconnecting" | "open" | "closed" | "error";
type Status = TerminalStatus;

const RECONNECT_ATTEMPTS = 8;
const RECONNECT_MAX_DELAY_MS = 10_000;
const CLOSE_SHELL_EXIT = 1000;
const CLOSE_TAKEN_OVER = 4001;

/**
 * fill — терминал на всю высоту родителя (страница задачи: панель
 * терминала с собственной шапкой и статусом), статус тогда не пишется под
 * терминалом, а уходит наверх через onStatusChange. Без fill — прежняя
 * фиксированная высота (урок, дуэль, конструктор).
 */
export function TerminalView({
  taskId,
  fill = false,
  onStatusChange,
}: {
  taskId: number;
  fill?: boolean;
  onStatusChange?: (status: TerminalStatus) => void;
}) {
  const containerRef = useRef<HTMLDivElement>(null);
  const [status, setStatusState] = useState<Status>("connecting");
  const onStatusRef = useRef(onStatusChange);
  useEffect(() => {
    onStatusRef.current = onStatusChange;
  }, [onStatusChange]);

  useEffect(() => {
    let disposed = false;
    let socket: WebSocket | undefined;
    let attempt = 0;
    let everOpened = false;
    let reconnectTimer: ReturnType<typeof setTimeout> | undefined;

    const terminal = new Terminal({
      cursorBlink: true,
      fontFamily: "var(--font-jetbrains-mono), monospace",
      fontSize: 14,
      theme: { background: "#1e1e1e" },
    });
    const fitAddon = new FitAddon();
    terminal.loadAddon(fitAddon);

    if (containerRef.current) {
      terminal.open(containerRef.current);
      fitAddon.fit();
    }

    // Статус — и в своё состояние, и наверх (панель терминала на странице
    // задачи показывает его в шапке).
    function setStatus(next: Status) {
      setStatusState(next);
      onStatusRef.current?.(next);
    }

    const textEncoder = new TextEncoder();

    function sendInput(data: string) {
      if (socket?.readyState !== WebSocket.OPEN) return;
      socket.send(textEncoder.encode(data));
    }

    terminal.onData(sendInput);
    terminal.onResize(({ cols, rows }) => {
      if (socket?.readyState !== WebSocket.OPEN) return;
      socket.send(JSON.stringify({ type: "resize", cols, rows }));
    });

    // Пауза растёт: 1, 2, 4, 8, 10, 10… секунд; после исчерпания попыток —
    // «соединение закрыто» (кнопка перезапуска песочницы остаётся).
    function scheduleReconnect() {
      if (disposed) return;
      if (attempt >= RECONNECT_ATTEMPTS) {
        setStatus("closed");
        return;
      }
      setStatus("reconnecting");
      const delay = Math.min(1000 * 2 ** attempt, RECONNECT_MAX_DELAY_MS);
      attempt += 1;
      reconnectTimer = setTimeout(connect, delay);
    }

    async function connect() {
      let ticket: string;
      try {
        const tokenRes = await fetch("/api/sandbox-token");
        if (disposed) return;
        if (!tokenRes.ok) {
          // Сессия не обновилась — повтор не поможет, а при сетевой ошибке
          // ниже (catch) пробуем снова.
          setStatus("error");
          return;
        }
        ticket = ((await tokenRes.json()) as { ticket: string }).ticket;
      } catch {
        scheduleReconnect();
        return;
      }
      if (disposed) return;

      const base = process.env.NEXT_PUBLIC_TERMINAL_PROXY_URL;
      if (!base) {
        setStatus("error");
        return;
      }
      const params = new URLSearchParams({
        ticket,
        cols: String(terminal.cols),
        rows: String(terminal.rows),
      });
      const wsUrl = `${base.replace(/^http/, "ws")}/tasks/${taskId}/terminal?${params}`;

      const ws = new WebSocket(wsUrl);
      socket = ws;
      ws.binaryType = "arraybuffer";

      ws.addEventListener("open", () => {
        if (disposed) return;
        attempt = 0;
        // Сервер присылает недавний вывод шелла заново — экран перерисуется
        // с нуля, а не допишется поверх старого.
        if (everOpened) terminal.reset();
        everOpened = true;
        setStatus("open");
        terminal.focus();
      });

      ws.addEventListener("message", (event) => {
        terminal.write(new Uint8Array(event.data as ArrayBuffer));
      });

      ws.addEventListener("close", (event) => {
        if (disposed || socket !== ws) return;
        if (event.code === CLOSE_SHELL_EXIT || event.code === CLOSE_TAKEN_OVER) {
          setStatus("closed");
          return;
        }
        scheduleReconnect();
      });
    }

    connect();

    // Не только resize окна: панель терминала меняет размер и без него
    // (развернуть на весь экран, перетащить разделитель, открыть шторку).
    const observer = new ResizeObserver(() => {
      if (containerRef.current && containerRef.current.clientWidth > 0) fitAddon.fit();
    });
    if (containerRef.current) observer.observe(containerRef.current);

    return () => {
      disposed = true;
      clearTimeout(reconnectTimer);
      observer.disconnect();
      socket?.close();
      terminal.dispose();
    };
  }, [taskId]);

  if (fill) {
    return <div ref={containerRef} className="h-full min-h-0 w-full overflow-hidden bg-[#1e1e1e] p-2" />;
  }

  return (
    <div>
      <div
        ref={containerRef}
        className="h-[480px] w-full overflow-hidden rounded-lg border border-border bg-[#1e1e1e] p-2"
      />
      {status === "connecting" && <p className="mt-2 text-sm text-muted-foreground">Подключаемся…</p>}
      {status === "error" && (
        <p className="mt-2 text-sm text-danger">Не удалось подключиться к терминалу.</p>
      )}
      {status === "reconnecting" && (
        <p className="mt-2 text-sm text-muted-foreground">Связь потеряна — переподключаемся…</p>
      )}
      {status === "closed" && (
        <p className="mt-2 text-sm text-muted-foreground">Соединение закрыто.</p>
      )}
    </div>
  );
}
