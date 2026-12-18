import { StackPageSkeleton } from "@/shared/ui/page-skeletons";

// Сабмиты миссии.
export default function Loading() {
  return <StackPageSkeleton className="max-w-content" rows={8} />;
}
