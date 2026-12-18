import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import { CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";
import { getAdminUserCard, getMe, userRoleLabel } from "@/entities/user";
import { profileHref } from "@/entities/user/model/href";
import { listCourses } from "@/entities/course";
import { RoleSelect } from "@/features/change-role";
import { UserAccountActions, UserEnrollments } from "@/features/manage-user";
import { PageContainer } from "@/shared/ui";
import { Badge } from "@/shared/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

// Карточка пользователя (admin): профиль и статус, действия над аккаунтом
// (блокировка, ссылка сброса пароля, подтверждение почты), записи на курсы.
export async function AdminUserDetailView({ id }: { id: string }) {
  const session = await requireSession();
  const [me, user, courses] = await Promise.all([
    getMe(session.accessToken),
    getAdminUserCard(session.accessToken, id).catch((err) => {
      if (err instanceof CoreApiError && (err.status === 404 || err.status === 400)) return null;
      throw err;
    }),
    listCourses(session.accessToken),
  ]);
  if (!user) notFound();

  const enrolled = new Set(user.enrollments.map((e) => e.course_id));
  // Черновик отсекает и сам core-api (400), но предлагать его незачем.
  const options = courses.filter((c) => c.state !== "draft" && !enrolled.has(c.id)).map((c) => ({ id: c.id, title: c.title }));
  const isSelf = user.id === me.id;

  return (
    <PageContainer>
      <div className="flex flex-col gap-4">
        <Link href="/admin/users" className="inline-flex items-center gap-1.5 font-mono text-[12px] text-muted-foreground hover:text-foreground">
          <ArrowLeft className="size-3.5" />
          Все пользователи
        </Link>

        <Card>
          <CardHeader className="gap-1 p-5 pb-3">
            <div className="flex flex-wrap items-center gap-2">
              <CardTitle className="font-mono text-[19px] font-bold tracking-tight">@{user.nickname}</CardTitle>
              {user.blocked_at && <Badge variant="destructive">заблокирован</Badge>}
              {!user.email_verified && <Badge variant="outline">почта не подтверждена</Badge>}
            </div>
            {user.display_name && user.display_name !== user.nickname && (
              <p className="text-[14px] text-muted-foreground">{user.display_name}</p>
            )}
          </CardHeader>
          <CardContent className="flex flex-col gap-5 p-5 pt-2">
            <dl className="grid gap-x-8 gap-y-3 font-mono text-[12.5px] sm:grid-cols-2 xl:grid-cols-4">
              <Fact label="почта">{user.email}</Fact>
              <Fact label="зарегистрирован">
                <LocalDateTime value={user.created_at} options={{ day: "numeric", month: "long", year: "numeric" }} />
              </Fact>
              <Fact label="последний заход">
                {user.last_seen_at ? (
                  <LocalDateTime value={user.last_seen_at} options={{ day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }} />
                ) : (
                  "не заходил"
                )}
              </Fact>
              <Fact label="роль">
                <RoleSelect userId={user.id} nickname={user.nickname} role={user.role} isSelf={isSelf} />
              </Fact>
            </dl>
            {user.blocked_at && (
              <p className="rounded-md border border-destructive/40 bg-destructive/5 px-3 py-2 text-[13px]">
                Заблокирован{" "}
                <LocalDateTime value={user.blocked_at} options={{ day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }} />
                {user.blocked_reason ? ` — ${user.blocked_reason}` : ""}
              </p>
            )}
            <UserAccountActions
              userId={user.id}
              nickname={user.nickname}
              blocked={Boolean(user.blocked_at)}
              emailVerified={user.email_verified}
              canBlock={!isSelf && user.role !== "admin"}
            />
            <p className="font-mono text-[11.5px] text-muted-foreground">
              {userRoleLabel[user.role]} ·{" "}
              <Link href={profileHref(user.nickname)} className="text-brand hover:underline">
                публичный профиль
              </Link>
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="p-5 pb-3">
            <Eyebrow>курсы</Eyebrow>
          </CardHeader>
          <CardContent className="p-5 pt-0">
            <UserEnrollments userId={user.id} enrollments={user.enrollments} options={options} />
          </CardContent>
        </Card>
      </div>
    </PageContainer>
  );
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <dt className="text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">{label}</dt>
      <dd>{children}</dd>
    </div>
  );
}
