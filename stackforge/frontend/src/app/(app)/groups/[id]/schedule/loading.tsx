import { ListRowsSkeleton } from "@/shared/ui/page-skeletons";

// Расписание потока — список уроков с двумя датами; вкладки остаются в layout.
export default function Loading() {
  return <ListRowsSkeleton rows={6} />;
}
