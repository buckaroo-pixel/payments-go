import { StackyStartSkeleton } from "@/shared/ui/page-skeletons";

// Только контент справа от рейки (стартовый экран /stacky и, пока открывается,
// переход в раздел): рейка — часть layout.tsx, у неё свой Suspense.
export default function Loading() {
  return <StackyStartSkeleton />;
}
