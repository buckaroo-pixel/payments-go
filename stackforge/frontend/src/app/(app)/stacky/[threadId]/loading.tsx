import { StackyChatSkeleton } from "@/shared/ui/page-skeletons";

// Только контент справа от рейки: рейка — часть layout.tsx, уже
// отрисована и не перезагружается при переходе между тредами.
export default function Loading() {
  return <StackyChatSkeleton />;
}
