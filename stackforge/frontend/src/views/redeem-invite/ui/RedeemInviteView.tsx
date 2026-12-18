import Link from "next/link";
import { redirect } from "next/navigation";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import { Button } from "@/shared/ui/button";

interface RedeemResponse {
  course_id: number;
}

// Не форма и не клиентский компонент: сам факт захода на страницу и есть
// действие — токен из URL погашается за счёт requireSession() + один POST.
// На успехе сразу редиректим на курс, на ошибке (просрочен/уже погашен/не
// найден) остаёмся на месте и показываем сообщение — редиректить здесь
// некуда, это не форма с повторной попыткой.
export async function RedeemInviteView({ token }: { token: string }) {
  const session = await requireSession();

  let courseId: number;
  try {
    const result = await coreApiFetch<RedeemResponse>(`/invites/${token}/redeem`, {
      method: "POST",
      accessToken: session.accessToken,
    });
    courseId = result.course_id;
  } catch (err) {
    const message = err instanceof Error ? err.message : "не удалось принять приглашение";
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-6 bg-surface-muted px-4 py-24 text-center">
        <div className="flex flex-col items-center gap-2">
          <h1 className="text-2xl font-semibold tracking-tight text-foreground">Приглашение недействительно</h1>
          <p className="max-w-sm text-sm text-muted-foreground">{message}</p>
        </div>
        <Button asChild>
          <Link href="/courses">К курсам</Link>
        </Button>
      </div>
    );
  }

  redirect(`/courses/${courseId}`);
}
