import { CardGridSkeleton } from "@/shared/ui/page-skeletons";

// Витрина — сетка карточек курсов.
export default function Loading() {
  return (
    <div className="mx-auto w-full max-w-content px-4 py-10 sm:px-6">
      <CardGridSkeleton count={6} />
    </div>
  );
}
