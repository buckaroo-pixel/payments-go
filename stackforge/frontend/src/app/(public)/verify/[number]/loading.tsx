import { Skeleton } from "@/shared/ui/skeleton";

// Скелетон карточки результата проверки.
export default function Loading() {
  return (
    <div className="mx-auto flex w-full max-w-xl flex-1 flex-col justify-center px-4 py-12 sm:px-6">
      <div className="flex flex-col items-center gap-4 border-2 px-6 py-10">
        <Skeleton className="size-10" />
        <Skeleton className="h-3 w-32" />
        <Skeleton className="h-7 w-64 max-w-full" />
        <Skeleton className="h-6 w-80 max-w-full" />
        <Skeleton className="mt-2 h-12 w-full" />
      </div>
    </div>
  );
}
