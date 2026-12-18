import { StackPageSkeleton } from "@/shared/ui/page-skeletons";

// Страница курса — заголовок, программа, отзывы.
export default function Loading() {
  return (
    <div className="mx-auto w-full max-w-content px-4 py-10 sm:px-6">
      <StackPageSkeleton rows={4} back={false} />
    </div>
  );
}
