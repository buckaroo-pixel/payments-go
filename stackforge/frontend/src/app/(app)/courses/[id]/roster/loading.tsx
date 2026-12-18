import { StackPageSkeleton } from "@/shared/ui/page-skeletons";

// Ростер курса — список студентов.
export default function Loading() {
  return <StackPageSkeleton rows={6} />;
}
