import { Target } from "lucide-react";
import type { MissionsPage } from "@/entities/task";
import { CreateMissionButton } from "@/features/manage-task";
import { plural } from "@/shared/lib";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Table, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import { AdminMissionRows } from "./AdminMissionRows";
import { Eyebrow } from "@/shared/ui/kit";
import { EmptyState } from "@/shared/ui";

const TASK_FORMS: [string, string, string] = ["задача", "задачи", "задач"];

// AdminMissionsTable — "Каталог задач" глазами админа: та же витрина, что у
// студента в «Миссиях» (тир, теги, ветка, решили/процент сдач), плюс то,
// ради чего экран открывают, — видна ли задача студентам. Порядок — как
// отдал сервер (GET /tasks, по дате создания), фронт не пересортировывает.
// Строка ведёт на страницу задачи: там содержимое, тест-кейсы, тир и теги.
// Счётчики — по всему каталогу (total_count, unverified_count), не по
// странице.
export function AdminMissionsTable({ page }: { page: MissionsPage }) {
  const total = page.total_count;
  const hidden = page.unverified_count ?? 0;

  return (
    <Card className="min-w-0">
      <CardHeader className="flex-row items-center justify-between gap-3 space-y-0 px-4 py-3">
        <Eyebrow>
          {total} {plural(total, TASK_FORMS)}
          {hidden > 0 && <span className="text-state"> · {hidden} не видно студентам</span>}
        </Eyebrow>
        <CreateMissionButton />
      </CardHeader>
      <CardContent className="p-0">
        {total === 0 ? (
          <EmptyState
            icon={Target}
            title="В каталоге пока нет задач"
            description="Задачи вне курсов — это миссии и дуэли. Заведите первую: студенты увидят её после трёх контрольных прогонов."
            className="mx-4 mb-4"
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead className="h-9 w-16 pl-4">
                  <Eyebrow>тир</Eyebrow>
                </TableHead>
                <TableHead className="h-9">
                  <Eyebrow>задача</Eyebrow>
                </TableHead>
                <TableHead className="hidden h-9 w-40 lg:table-cell">
                  <Eyebrow>ветка</Eyebrow>
                </TableHead>
                <TableHead className="h-9 w-36">
                  <Eyebrow>проверка</Eyebrow>
                </TableHead>
                <TableHead className="hidden h-9 w-24 text-right md:table-cell">
                  <Eyebrow className="text-right">решили</Eyebrow>
                </TableHead>
                <TableHead className="h-9 w-20 pr-4 text-right">
                  <Eyebrow className="text-right">сдачи</Eyebrow>
                </TableHead>
              </TableRow>
            </TableHeader>
            <AdminMissionRows page={page} />
          </Table>
        )}
      </CardContent>
    </Card>
  );
}
