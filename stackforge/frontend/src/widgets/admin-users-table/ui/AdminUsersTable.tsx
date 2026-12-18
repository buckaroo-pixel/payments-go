import Link from "next/link";
import { Search, Users } from "lucide-react";
import {
  USER_ROLES,
  USER_SORTS,
  USER_STATUSES,
  userRoleLabel,
  userSortLabel,
  userStatusLabel,
  type AdminUser,
  type OffsetPage,
} from "@/entities/user";
import { RoleSelect } from "@/features/change-role";
import { plural } from "@/shared/lib";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Input } from "@/shared/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import { Eyebrow } from "@/shared/ui/kit";
import { EmptyState } from "@/shared/ui";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

const USER_FORMS: [string, string, string] = ["пользователь", "пользователя", "пользователей"];
const ANY = "all";

export interface UsersFilter {
  q: string;
  role: string;
  status: string;
  sort: string;
}

// Адрес списка с фильтрами; курсор — «Показать ещё».
function usersHref(f: UsersFilter, cursor?: string): string {
  const p = new URLSearchParams();
  if (f.q) p.set("q", f.q);
  if (f.role) p.set("role", f.role);
  if (f.status) p.set("status", f.status);
  if (f.sort && f.sort !== "created") p.set("sort", f.sort);
  if (cursor) p.set("cursor", cursor);
  const qs = p.toString();
  return qs ? `/admin/users?${qs}` : "/admin/users";
}

// Пользователи платформы для админа: поиск, фильтры роли и статуса, порядок —
// обычная GET-форма (состояние в URL, отбор и порядок делает core-api).
// Роль меняется прямо в строке, остальное (блокировка, сброс пароля, записи
// на курсы) — в карточке. Список постраничный: число — total_count, а не
// длина страницы.
export function AdminUsersTable({ users, filter, meId }: { users: OffsetPage<AdminUser>; filter: UsersFilter; meId: number }) {
  const filtered = filter.q !== "" || filter.role !== "" || filter.status !== "";

  return (
    <Card className="min-w-0">
      <CardHeader className="flex-col gap-3 space-y-0 px-4 py-3 xl:flex-row xl:items-center xl:justify-between">
        <Eyebrow>
          {users.total_count} {plural(users.total_count, USER_FORMS)}
          {filtered ? " по запросу" : ""}
        </Eyebrow>
        <form method="get" action="/admin/users" className="flex flex-wrap items-center gap-2">
          <Input
            name="q"
            defaultValue={filter.q}
            placeholder="ник, email или имя"
            className="h-9 w-52 font-mono text-[12px]"
            aria-label="Поиск пользователей"
          />
          <Select name="role" defaultValue={filter.role || ANY}>
            <SelectTrigger className="h-9 w-40 font-mono text-[12px]" aria-label="Роль">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ANY} className="font-mono text-[12px]">
                любая роль
              </SelectItem>
              {USER_ROLES.map((r) => (
                <SelectItem key={r} value={r} className="font-mono text-[12px]">
                  {userRoleLabel[r]}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select name="status" defaultValue={filter.status || ANY}>
            <SelectTrigger className="h-9 w-48 font-mono text-[12px]" aria-label="Статус">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ANY} className="font-mono text-[12px]">
                любой статус
              </SelectItem>
              {USER_STATUSES.map((s) => (
                <SelectItem key={s} value={s} className="font-mono text-[12px]">
                  {userStatusLabel[s]}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select name="sort" defaultValue={filter.sort || "created"}>
            <SelectTrigger className="h-9 w-44 font-mono text-[12px]" aria-label="Порядок">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {USER_SORTS.map((s) => (
                <SelectItem key={s} value={s} className="font-mono text-[12px]">
                  {userSortLabel[s]}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button type="submit" variant="outline" size="sm" className="h-9 gap-1.5">
            <Search className="size-3.5" />
            Найти
          </Button>
        </form>
      </CardHeader>
      <CardContent className="p-0">
        {users.items.length === 0 ? (
          filtered ? (
            <EmptyState
              icon={Search}
              title="По запросу никого нет"
              description={
                <>
                  Проверьте написание ника или email, или{" "}
                  <Link href="/admin/users" className="text-brand hover:underline">
                    сбросьте фильтр
                  </Link>
                  .
                </>
              }
              className="border-0"
            />
          ) : (
            <EmptyState
              icon={Users}
              title="Пользователей пока нет"
              description="Появятся после первой регистрации или погашенного приглашения."
              className="border-0"
            />
          )
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead className="h-9 pl-4">
                  <Eyebrow>пользователь</Eyebrow>
                </TableHead>
                <TableHead className="hidden h-9 md:table-cell">
                  <Eyebrow>email</Eyebrow>
                </TableHead>
                <TableHead className="h-9 w-48">
                  <Eyebrow>роль</Eyebrow>
                </TableHead>
                <TableHead className="hidden h-9 w-40 lg:table-cell">
                  <Eyebrow>заходил</Eyebrow>
                </TableHead>
                <TableHead className="hidden h-9 w-36 pr-4 text-right md:table-cell">
                  <Eyebrow className="text-right">зарегистрирован</Eyebrow>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {users.items.map((u) => (
                <TableRow key={u.id}>
                  <TableCell className="pl-4">
                    <div className="flex flex-wrap items-center gap-2">
                      <Link href={`/admin/users/${u.id}`} className="font-mono text-[13px] hover:text-brand hover:underline">
                        @{u.nickname}
                      </Link>
                      {u.blocked_at && <Badge variant="destructive">заблокирован</Badge>}
                      {!u.email_verified && <Badge variant="outline">почта не подтверждена</Badge>}
                    </div>
                    {u.display_name && u.display_name !== u.nickname && (
                      <div className="mt-0.5 text-[12.5px] text-muted-foreground">{u.display_name}</div>
                    )}
                    <div className="mt-0.5 font-mono text-[11.5px] text-muted-foreground md:hidden">{u.email}</div>
                  </TableCell>
                  <TableCell className="hidden font-mono text-[12px] text-muted-foreground md:table-cell">{u.email}</TableCell>
                  <TableCell>
                    <RoleSelect userId={u.id} nickname={u.nickname} role={u.role} isSelf={u.id === meId} />
                  </TableCell>
                  <TableCell className="hidden whitespace-nowrap font-mono text-[12px] text-muted-foreground lg:table-cell">
                    {u.last_seen_at ? (
                      <LocalDateTime value={u.last_seen_at} options={{ day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }} />
                    ) : (
                      "не заходил"
                    )}
                  </TableCell>
                  <TableCell className="hidden whitespace-nowrap pr-4 text-right font-mono text-[12px] text-muted-foreground md:table-cell">
                    <LocalDateTime value={u.created_at} options={{ day: "numeric", month: "long", year: "numeric" }} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
        {users.next_cursor && (
          <div className="border-t px-4 py-3 text-right">
            <Link href={usersHref(filter, users.next_cursor)} className="text-sm text-brand hover:opacity-80">
              Показать ещё →
            </Link>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
