import { StackyEmptyView } from "@/views/stacky";
import { GREETINGS } from "@/widgets/stacky-chat";

// Фраза приветствия выбирается на сервере, на каждый заход своя.
export const dynamic = "force-dynamic";

function pickGreeting(): number {
  return Math.floor(Math.random() * GREETINGS.length);
}

export default function Page() {
  return <StackyEmptyView greetingIndex={pickGreeting()} />;
}
