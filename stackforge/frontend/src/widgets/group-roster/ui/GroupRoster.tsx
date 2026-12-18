import Link from "next/link";
import { AlertTriangle, Check, Search, Users } from "lucide-react";
import { cn } from "cn";
import {
  ROSTER_SORTS,
  ROSTER_STATUSES,
  applyRosterView,
  rosterSortLabel,
  rosterStatusLabel,
  type GroupRosterEntry,
  type RosterView,
} from "@/entities/group";
import { plural } from "@/shared/lib";
import { WriteNoteDialog } from "@/features/write-student-note";
import { AddMemberDialog, RemoveMemberButton } from "@/features/manage-group";
import { UserAvatar } from "@/entities/avatar";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { Input } from "@/shared/ui/input";
import { Progress } from "@/shared/ui/progress";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import { Eyebrow } from "@/shared/ui/kit";
import { EmptyState } from "@/shared/ui";


function attentionText(entry: GroupRosterEntry): string {
  const a = entry.attention;
  if (!a) return "";
  if (a.type === "stuck_test") return `валит тест «${a.test_name}» — ${a.attempts} попыток`;
  return `не заходил ${a.days} ${plural(a.days ?? 0, ["день", "дня", "дней"])}`;
}

const ANY = "all";

// Порядок строк по умолчанию — с бэкенда (см. groups, sortRosterByNeed):
// сверху те, кому нужен учитель, это единственное, ради чего он открывает
// экран. Поиск, отбор по состоянию и другие порядки — вид `view` из адреса
// (`?q=&status=&sort=`, GET-форма без клиентского JS), считается один раз на
// сервере в applyRosterView. Убрать студента может любой, кто видит
// экран (владелец или admin); добавить поиском — admin или владелец
// (canAddMembers).
export function GroupRoster({
  groupId,
  courseId,
  roster,
  view,
  canAddMembers,
}: {
  groupId: number;
  courseId: number;
  /** Весь состав потока — по нему считаются «уже в потоке» и счётчик. */
  roster: GroupRosterEntry[];
  view: RosterView;
  canAddMembers: boolean;
}) {
  const shown = applyRosterView(roster, view);
  const filtered = view.q !== "" || view.status !== "";
  const addMember = canAddMembers ? <AddMemberDialog groupId={groupId} memberIds={roster.map((s) => s.user_id)} /> : null;
  return (
    <Card className="flex min-h-[420px] flex-col xl:min-h-0 xl:flex-1">
      <CardHeader className="flex-row items-center justify-between space-y-0 px-5 py-4">
        <span className="flex items-center gap-2">
          <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Студенты</CardTitle>
          {roster.length > 0 && (
            <Badge variant="outline" className="whitespace-nowrap font-mono text-[11px] font-normal">
              {filtered ? `${shown.length} из ${roster.length}` : roster.length}
            </Badge>
          )}
        </span>
        {roster.length > 0 && addMember}
      </CardHeader>
      {roster.length > 1 && (
        <form method="get" action={`/groups/${groupId}`} className="flex flex-wrap items-center gap-2 border-t px-5 py-3">
          <Input
            name="q"
            defaultValue={view.q}
            placeholder="ник студента"
            className="h-9 w-44 font-mono text-[12px]"
            aria-label="Поиск по студентам"
          />
          <Select name="status" defaultValue={view.status || ANY}>
            <SelectTrigger className="h-9 w-48 font-mono text-[12px]" aria-label="Состояние">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ANY} className="font-mono text-[12px]">
                все студенты
              </SelectItem>
              {ROSTER_STATUSES.map((st) => (
                <SelectItem key={st} value={st} className="font-mono text-[12px]">
                  {rosterStatusLabel[st]}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select name="sort" defaultValue={view.sort}>
            <SelectTrigger className="h-9 w-52 font-mono text-[12px]" aria-label="Порядок">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {ROSTER_SORTS.map((so) => (
                <SelectItem key={so} value={so} className="font-mono text-[12px]">
                  {rosterSortLabel[so]}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button type="submit" variant="outline" size="sm" className="h-9 gap-1.5">
            <Search className="size-3.5" />
            Найти
          </Button>
          {(filtered || view.sort !== "need") && (
            <Link href={`/groups/${groupId}`} className="font-mono text-[12px] text-brand hover:underline">
              Сбросить
            </Link>
          )}
        </form>
      )}
      <CardContent className="min-h-0 flex-1 overflow-auto p-0">
        {roster.length === 0 ? (
          <EmptyState
            icon={Users}
            title="В потоке пока нет студентов"
            description={
              canAddMembers
                ? "Добавьте участников, чтобы увидеть прогресс и очередь проверки."
                : "Состав потока ведёт администратор платформы — как только он добавит студентов, здесь появится их прогресс."
            }
            action={addMember}
            className="border-none"
          />
        ) : shown.length === 0 ? (
          <EmptyState
            icon={Search}
            title="Никого не нашлось"
            description="Измените поиск или состояние — или сбросьте фильтр."
            className="border-none"
          />
        ) : (
          <Table>
            <TableHeader className="sticky top-0 z-10 bg-card">
              <TableRow className="hover:bg-transparent">
                <TableHead className="pl-5">
                  <Eyebrow>студент</Eyebrow>
                </TableHead>
                <TableHead className="w-32 md:w-48">
                  <Eyebrow>прогресс</Eyebrow>
                </TableHead>
                <TableHead className="hidden w-28 text-right sm:table-cell">
                  <Eyebrow className="text-right">задач сдано</Eyebrow>
                </TableHead>
                <TableHead className="hidden w-64 md:table-cell">
                  <Eyebrow>внимание</Eyebrow>
                </TableHead>
                <TableHead className="w-12 pr-5">
                  <span className="sr-only">действия</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {shown.map((s) => (
                <TableRow key={s.user_id}>
                  <TableCell className="pl-5">
                    <span className="flex items-center gap-2.5">
                      <UserAvatar userId={s.user_id} />
                      <span className="font-mono text-[13px]">{s.nickname}</span>
                    </span>
                  </TableCell>
                  <TableCell>
                    <span className="flex items-center gap-3">
                      <Progress value={s.progress_pct} className={cn("h-1.5", s.attention && "[&>div]:bg-state")} />
                      <span className="w-10 shrink-0 text-right font-mono text-[12px] text-muted-foreground">
                        {s.progress_pct}%
                      </span>
                    </span>
                  </TableCell>
                  <TableCell className="hidden whitespace-nowrap text-right font-mono text-[13px] sm:table-cell">
                    {s.solved_count}
                  </TableCell>
                  <TableCell className="hidden md:table-cell">
                    {s.attention ? (
                      <div className="flex flex-col items-start gap-1.5">
                        <span className="flex items-center gap-2 text-[12.5px] text-state">
                          <AlertTriangle className="size-3.5 shrink-0" />
                          <span className="min-w-0 truncate">{attentionText(s)}</span>
                        </span>
                        <div className="flex flex-wrap gap-1.5">
                          {/* Только у stuck_test есть куда вести — у inactive нет
                              конкретной задачи, строка остаётся фактом без действия. */}
                          {s.attention.type === "stuck_test" && s.attention.task_id && (
                            <Button asChild variant="outline" size="xs">
                              <Link href={`/courses/${courseId}/tasks/${s.attention.task_id}/submissions?student=${s.user_id}`}>
                                посмотреть попытки
                              </Link>
                            </Button>
                          )}
                          <WriteNoteDialog groupId={groupId} studentId={s.user_id} studentNickname={s.nickname} />
                        </div>
                      </div>
                    ) : (
                      <span className="flex items-center gap-2 font-mono text-[11.5px] text-muted-foreground">
                        <Check className="size-3.5 shrink-0 text-success" />
                        идёт по плану
                      </span>
                    )}
                  </TableCell>
                  <TableCell className="pr-5 text-right">
                    <RemoveMemberButton groupId={groupId} studentId={s.user_id} studentNickname={s.nickname} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}
