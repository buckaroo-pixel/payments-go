import { StackPageSkeleton } from "@/shared/ui/page-skeletons";

// Сабмиты задачи — таблица на всю ширину.
export default function Loading() {
  return <StackPageSkeleton className="max-w-content" rows={8} />;
}
