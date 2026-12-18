import { auth } from "@/auth";
import { isUsableSession } from "@/shared/session";
import { AppShell } from "@/widgets/app-shell";
import { SiteHeader } from "@/widgets/site-header";
import { NotFoundScreen } from "@/shared/ui";

// 404 для адреса, которого нет вовсе (не совпал ни один маршрут): вошедшему
// пользователю показываем его каркас, гостю — публичную шапку сайта.
export default async function RootNotFound() {
  const session = await auth();
  if (isUsableSession(session)) {
    return (
      <AppShell>
        <NotFoundScreen />
      </AppShell>
    );
  }
  return (
    <div className="flex min-h-full flex-1 flex-col">
      <SiteHeader />
      <main className="flex flex-1 flex-col">
        <NotFoundScreen primary={false} />
      </main>
    </div>
  );
}
