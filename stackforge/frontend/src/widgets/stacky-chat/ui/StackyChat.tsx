"use client";

import { useEffect, useRef, useState } from "react";
import { Check, Copy, Pencil, RefreshCw, Square, Volume2, type LucideIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { cn } from "cn";
import { Markdown, StackyAvatar } from "@/shared/ui";
import { Button } from "@/shared/ui/button";
import { Textarea } from "@/shared/ui/textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/shared/ui/tooltip";
import { copyText, markdownSpeech } from "@/shared/lib";
// Напрямую из .../ui/UserAvatar, не через бочку entities/avatar: та
// реэкспортирует и server-only API (entities/avatar/server.ts), которое
// клиентскому компоненту импортировать нельзя (см. local/no-value-import).
import { UserAvatar } from "@/entities/avatar/ui/UserAvatar";
import { pendingMessageKey } from "../model/prompts";
import { useSpeech } from "../model/use-speech";
import { AgentSteps, type StepView } from "./AgentSteps";
import { MessageComposer, useSendAssistantMessage, type SendPayload } from "@/features/send-assistant-message";
import type { AssistantMessage, AssistantMessageRole } from "@/entities/assistant-message";

interface DisplayMessage {
  // key — стабильный ключ React (не меняется, когда сервер присвоил id);
  // serverId — id в БД, нужен для правки вопроса (у только что созданного
  // появляется в событии done).
  key: string;
  serverId?: number;
  role: AssistantMessageRole;
  content: string;
  // Шаги агента (вызовы инструментов) — только у ответов ассистента.
  steps: StepView[];
  createdAt?: string;
  pending?: boolean;
  // Пустой ответ дольше SLOW_AFTER_MS — вероятно, бэкенд уже делает повтор
  // (см. backend command.Service.streamWithRetry): показываем честную
  // подпись вместо тишины, а не изображаем мгновенный ответ.
  slow?: boolean;
}

// Движок иногда не отвечает вовсе на первую попытку, и бэкенд делает один
// автоматический повтор (см. CLAUDE.md «Stacky», streamWithRetry) — порог
// чуть выше клиентского таймаута самой первой попытки (5 с), чтобы подпись
// появлялась примерно тогда, когда повтор уже реально идёт, а не раньше.
const SLOW_AFTER_MS = 6000;

function formatTime(iso: string): string {
  return new Date(iso).toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit" });
}

// StackyChat — шапка + лента сообщений + композер. initialMessages приходят
// от сервера уже в хронологическом порядке (view разворачивает страницу
// GET .../messages, которая отдаёт новые сверху — тот же keyset-приём, что
// у истории сабмитов). Стриминг ответа — через useSendAssistantMessage
// (features/send-assistant-message): дельты дописываются в локальное
// состояние по мере прихода, без обращения к серверу за каждым токеном.
// currentUser — своя аватарка-кабуто в пузырях вопросов (entities/avatar),
// не иконка-заглушка.
export function StackyChat({
  threadId,
  initialMessages,
  currentUser,
  suggestions,
}: {
  threadId: number;
  initialMessages: AssistantMessage[];
  currentUser: { id: number; frame: string };
  // Подсказки-вопросы для пустого чата (с сервера, случайный набор).
  suggestions: string[];
}) {
  const [messages, setMessages] = useState<DisplayMessage[]>(() =>
    initialMessages.map((m) => ({
      key: `srv-${m.id}`,
      serverId: m.id,
      role: m.role,
      content: m.content,
      steps: (m.steps ?? []).map((s) => ({ ...s, cards: s.cards ?? [] })),
      createdAt: m.created_at,
    })),
  );
  const [error, setError] = useState<string | null>(null);
  const router = useRouter();
  const { send, pending } = useSendAssistantMessage(threadId);
  const speech = useSpeech();
  const bottomRef = useRef<HTMLDivElement>(null);
  // Счётчик, не Date.now(): вызов Date.now() прямо в теле функции компонента
  // — импульсная функция (react-hooks/purity), мутация ref в обработчике
  // клика — разрешённый способ завести уникальный ключ локального сообщения.
  const localIdRef = useRef(0);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: "end" });
  }, [messages]);

  // startTurn — общий путь отправки, правки и перегенерации: prepare
  // готовит список (отбрасывает хвост, добавляет вопрос), в конец всегда
  // встаёт «печатающий» ответ Stacky, который заполняется стримом.
  function startTurn(payload: SendPayload, prepare: (prev: DisplayMessage[], userKey: string) => DisplayMessage[]) {
    setError(null);
    speech.stop();
    localIdRef.current += 1;
    const n = localIdRef.current;
    const userKey = `local-${n}-u`;
    const assistantKey = `local-${n}-a`;
    setMessages((prev) => [...prepare(prev, userKey), { key: assistantKey, role: "assistant", content: "", steps: [], pending: true }]);

    const slowTimer = setTimeout(() => {
      setMessages((prev) => prev.map((m) => (m.key === assistantKey ? { ...m, slow: true } : m)));
    }, SLOW_AFTER_MS);

    void send(payload, {
      onDelta: (chunk) => {
        clearTimeout(slowTimer);
        setMessages((prev) =>
          prev.map((m) => (m.key === assistantKey ? { ...m, content: m.content + chunk, slow: false } : m)),
        );
      },
      onStepStart: (step) => {
        clearTimeout(slowTimer);
        setMessages((prev) =>
          prev.map((m) =>
            m.key === assistantKey
              ? { ...m, slow: false, steps: [...m.steps, { ...step, status: "running", summary: "", cards: [] }] }
              : m,
          ),
        );
      },
      onStepDone: (done) => {
        setMessages((prev) =>
          prev.map((m) =>
            m.key === assistantKey
              ? { ...m, steps: m.steps.map((s) => (s.id === done.id ? { ...done, cards: done.cards ?? [] } : s)) }
              : m,
          ),
        );
      },
      onDone: (ids) => {
        clearTimeout(slowTimer);
        setMessages((prev) =>
          prev.map((m) => {
            if (m.key === assistantKey) {
              return { ...m, pending: false, createdAt: new Date().toISOString(), serverId: ids?.assistantMessageId };
            }
            if (m.key === userKey && ids) return { ...m, serverId: ids.userMessageId };
            return m;
          }),
        );
        // Рейка и заголовок берут название и порядок тредов с сервера —
        // после ответа перечитываем (чат хранит сообщения локально, не сбросится).
        router.refresh();
      },
      onError: (message) => {
        clearTimeout(slowTimer);
        setError(message);
        setMessages((prev) => prev.filter((m) => m.key !== assistantKey));
      },
    });
  }

  function handleSubmit(text: string) {
    startTurn({ text }, (prev, userKey) => [
      ...prev,
      { key: userKey, role: "user", content: text, steps: [], createdAt: new Date().toISOString() },
    ]);
  }

  // Правка вопроса: он и всё после него заменяются (на сервере тоже).
  function handleEdit(message: DisplayMessage, text: string) {
    if (message.serverId === undefined) return;
    startTurn({ text, editMessageId: message.serverId }, (prev, userKey) => {
      const at = prev.findIndex((m) => m.key === message.key);
      return [
        ...prev.slice(0, at),
        { key: userKey, role: "user", content: text, steps: [], createdAt: new Date().toISOString() },
      ];
    });
  }

  // Ответ заново: последний ответ Stacky убирается, вопрос остаётся.
  function handleRegenerate() {
    startTurn({ regenerate: true }, (prev) => (prev.at(-1)?.role === "assistant" ? prev.slice(0, -1) : prev));
  }

  // Первое сообщение с пустого экрана: текст ждёт в sessionStorage, забираем
  // один раз (ref — страховка от двойного эффекта в dev-режиме).
  const pendingSentRef = useRef(false);
  useEffect(() => {
    if (pendingSentRef.current) return;
    pendingSentRef.current = true;
    let text: string | null = null;
    try {
      text = sessionStorage.getItem(pendingMessageKey(threadId));
      if (text) sessionStorage.removeItem(pendingMessageKey(threadId));
    } catch {
      // хранилище недоступно — просто открываем чат
    }
    if (text) handleSubmit(text);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- запуск один раз на тред
  }, [threadId]);

  const lastAssistantKey = messages.findLast((m) => m.role === "assistant")?.key;

  return (
    <div className="flex h-full min-w-0 flex-1 flex-col">
      <div className="flex h-14 shrink-0 items-center gap-3 border-b bg-card px-4">
        <StackyAvatar size={32} />
        <div className="min-w-0 leading-tight">
          <p className="truncate font-mono text-sm font-medium text-foreground">Stacky</p>
          <p className="truncate text-xs text-muted-foreground">Учебный тьютор платформы</p>
        </div>
      </div>
      <div className="flex-1 overflow-y-auto">
        {messages.length === 0 ? (
          <div className="flex h-full flex-col items-center justify-center gap-4 px-6 text-center">
            <StackyAvatar size={80} />
            <div className="flex flex-col gap-1">
              <p className="text-lg font-medium text-foreground">Привет, я Stacky</p>
              <p className="max-w-md text-base text-muted-foreground">
                Помогу разобраться в теме курса или в самой платформе — ранги, дуэли, додзё, как сдать решение.
                Код конкретной задачи я не вижу и не ревьюю.
              </p>
            </div>
            <div className="flex flex-wrap justify-center gap-2 pt-1">
              {suggestions.map((prompt) => (
                <Button key={prompt} type="button" variant="outline" size="sm" onClick={() => handleSubmit(prompt)}>
                  {prompt}
                </Button>
              ))}
            </div>
          </div>
        ) : (
          <div className="mx-auto flex max-w-4xl flex-col gap-6 p-4 lg:p-8">
            {messages.map((m) => (
              <MessageBubble
                key={m.key}
                message={m}
                currentUser={currentUser}
                busy={pending}
                isLast={m.key === lastAssistantKey && m.key === messages.at(-1)?.key}
                speaking={speech.speakingKey === m.key}
                speechSupported={speech.supported}
                onEdit={(text) => handleEdit(m, text)}
                onRegenerate={handleRegenerate}
                onSpeak={() => speech.toggle(m.key, markdownSpeech(m.content))}
              />
            ))}
            {error && <p className="text-sm text-danger">{error}</p>}
          </div>
        )}
        <div ref={bottomRef} />
      </div>
      <MessageComposer disabled={pending} onSubmit={handleSubmit} />
    </div>
  );
}

function MessageBubble({
  message,
  currentUser,
  busy,
  isLast,
  speaking,
  speechSupported,
  onEdit,
  onRegenerate,
  onSpeak,
}: {
  message: DisplayMessage;
  currentUser: { id: number; frame: string };
  busy: boolean;
  // Последний ответ в ленте — только у него есть «Заново».
  isLast: boolean;
  speaking: boolean;
  speechSupported: boolean;
  onEdit: (text: string) => void;
  onRegenerate: () => void;
  onSpeak: () => void;
}) {
  const isUser = message.role === "user";
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const [copied, setCopied] = useState(false);

  async function handleCopy() {
    if (!(await copyText(message.content))) return;
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  }

  function startEditing() {
    setDraft(message.content);
    setEditing(true);
  }

  function saveEdit() {
    const text = draft.trim();
    if (!text) return;
    setEditing(false);
    if (text !== message.content) onEdit(text);
  }

  const copyAction = (
    <MessageAction onClick={handleCopy} icon={copied ? Check : Copy} label={copied ? "Скопировано" : "Копировать"} />
  );
  const actionsVisible = !message.pending && message.content !== "";

  return (
    <div className={cn("flex gap-3", isUser && "flex-row-reverse")}>
      {isUser ? (
        <UserAvatar userId={currentUser.id} frame={currentUser.frame} size={32} className="mx-0" />
      ) : (
        <StackyAvatar size={36} />
      )}
      {isUser ? (
        <div className={cn("flex min-w-0 flex-col items-end gap-1", editing ? "w-full max-w-[80%]" : "max-w-[80%]")}>
          {editing ? (
            <div className="flex w-full flex-col gap-2 rounded-lg border bg-card p-2">
              <Textarea
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                autoFocus
                rows={3}
                className="resize-none text-base md:text-base"
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.shiftKey) {
                    e.preventDefault();
                    saveEdit();
                  }
                  if (e.key === "Escape") setEditing(false);
                }}
              />
              <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(false)}>
                  Отмена
                </Button>
                <Button type="button" size="sm" disabled={!draft.trim()} onClick={saveEdit}>
                  Отправить
                </Button>
              </div>
            </div>
          ) : (
            <>
              <div className="min-w-0 rounded-lg bg-brand-soft px-4 py-2.5 text-base text-foreground">
                <p className="whitespace-pre-wrap">{message.content}</p>
              </div>
              <div className="flex items-center gap-1 px-1">
                {message.createdAt && (
                  <span className="mr-1 font-mono text-xs text-muted-foreground">{formatTime(message.createdAt)}</span>
                )}
                {copyAction}
                {message.serverId !== undefined && (
                  <MessageAction onClick={startEditing} icon={Pencil} label="Редактировать" disabled={busy} />
                )}
              </div>
            </>
          )}
        </div>
      ) : (
        // Без фона-пузыря: ответ Stacky растёт во всю доступную ширину
        // колонки, чтобы код/таблицы/списки не были сжаты узкой пилюлей —
        // Markdown сам выделяет блоки кода тёмной панелью (shared/ui/Markdown).
        <div className="flex min-w-0 max-w-[92%] flex-1 flex-col gap-1">
          <div className="min-w-0 text-base text-foreground">
            <AgentSteps steps={message.steps} />
            {message.content ? (
              <Markdown size="base">{message.content}</Markdown>
            ) : message.steps.some((s) => s.status === "running") ? null : (
              <span className="inline-flex items-center gap-1 text-muted-foreground">
                {message.slow ? "Долго думает, пробую ещё раз" : "Stacky печатает"}
                <span className="flex gap-0.5">
                  <span className="size-1 animate-pulse rounded-full bg-current [animation-delay:0ms]" />
                  <span className="size-1 animate-pulse rounded-full bg-current [animation-delay:150ms]" />
                  <span className="size-1 animate-pulse rounded-full bg-current [animation-delay:300ms]" />
                </span>
              </span>
            )}
          </div>
          {actionsVisible && (
            <div className="flex flex-wrap items-center gap-1 px-1">
              {message.createdAt && (
                <span className="mr-1 font-mono text-xs text-muted-foreground">{formatTime(message.createdAt)}</span>
              )}
              {copyAction}
              {isLast && <MessageAction onClick={onRegenerate} icon={RefreshCw} label="Ответить заново" disabled={busy} />}
              {speechSupported && (
                <MessageAction
                  onClick={onSpeak}
                  icon={speaking ? Square : Volume2}
                  label={speaking ? "Остановить озвучку" : "Прочитать вслух"}
                />
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

// Иконка-кнопка под сообщением; подпись — во всплывающей подсказке при
// наведении/фокусе (и как aria-label для скринридеров).
function MessageAction({
  onClick,
  icon: Icon,
  label,
  disabled,
}: {
  onClick: () => void;
  icon: LucideIcon;
  label: string;
  disabled?: boolean;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          onClick={onClick}
          disabled={disabled}
          aria-label={label}
          className="inline-flex size-7 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:pointer-events-none disabled:opacity-50"
        >
          <Icon className="size-4" />
        </button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}
