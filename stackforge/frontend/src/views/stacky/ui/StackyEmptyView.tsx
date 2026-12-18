import { requireSession } from "@/shared/session";
import { listAssistantSuggestions } from "@/entities/assistant-suggestion";
import { PageTitle } from "@/widgets/app-shell";
import { StackyStart } from "@/widgets/stacky-chat";

// Без выбранного треда — приветствие и поле ввода, как в большинстве чатов
// с нейросетями; первое сообщение само создаёт тред. Рейка — в
// app/(app)/stacky/layout.tsx, здесь только контент справа от неё.
export async function StackyEmptyView({ greetingIndex }: { greetingIndex: number }) {
  const session = await requireSession();
  const suggestions = await listAssistantSuggestions(session.accessToken);
  return (
    <>
      <PageTitle crumb="обучение" title="Stacky" />
      <StackyStart greetingIndex={greetingIndex} suggestions={suggestions} />
    </>
  );
}
