import { notFound } from "next/navigation";
import { requireSession } from "@/shared/session";
import { CoreApiError } from "@/shared/api";
import { listAssistantThreads } from "@/entities/assistant-thread";
import { listAssistantMessages } from "@/entities/assistant-message";
import { getMe } from "@/entities/user";
import { listAssistantSuggestions } from "@/entities/assistant-suggestion";
import { PageTitle } from "@/widgets/app-shell";
import { StackyChat } from "@/widgets/stacky-chat";

const MESSAGES_PAGE_LIMIT = 50;
const THREADS_PAGE_LIMIT = 50;

// Конкретный тред — только контент справа от рейки (рейка — в
// app/(app)/stacky/layout.tsx, не перерендеривается при переходе между
// тредами). Список тредов здесь заново — только ради заголовка в шапке
// (найти title по id); сама рейка берёт данные из layout независимо.
export async function StackyThreadView({ threadId }: { threadId: string }) {
  const session = await requireSession();
  const id = Number(threadId);
  if (!Number.isInteger(id)) {
    notFound();
  }

  let messagesPage: Awaited<ReturnType<typeof listAssistantMessages>>;
  try {
    messagesPage = await listAssistantMessages(session.accessToken, id, undefined, MESSAGES_PAGE_LIMIT);
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) notFound();
    throw err;
  }
  // Подсказки нужны только пустому чату — лишний запрос не делаем.
  const [threadsPage, me, suggestions] = await Promise.all([
    listAssistantThreads(session.accessToken, undefined, THREADS_PAGE_LIMIT),
    getMe(session.accessToken),
    messagesPage.items.length === 0 ? listAssistantSuggestions(session.accessToken) : Promise.resolve([]),
  ]);
  // Сервер отдаёт новые сверху (keyset по id DESC) — для ленты сообщений
  // нужен хронологический порядок.
  const initialMessages = [...messagesPage.items].reverse();
  const activeThread = threadsPage.items.find((t) => t.id === id);

  return (
    <>
      <PageTitle crumb="обучение / stacky" title={activeThread?.title ?? "Stacky"} />
      <StackyChat
        key={id}
        threadId={id}
        initialMessages={initialMessages}
        currentUser={{ id: me.id, frame: me.avatar.frame }}
        suggestions={suggestions}
      />
    </>
  );
}
