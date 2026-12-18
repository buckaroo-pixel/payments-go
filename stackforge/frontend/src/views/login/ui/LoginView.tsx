import { redirect } from "next/navigation";
import { CheckCircle2 } from "lucide-react";
import { auth } from "@/auth";
import { isUsableSession } from "@/shared/session";
import { AuthTabs } from "@/widgets/auth-sheet";

// callbackUrl приходит из query-параметра (proxy.ts дописывает его при
// редиректе неавторизованного пользователя на /login) — доверять ему
// нельзя без проверки: строка вида "https://evil.example" или "//evil.
// example" увела бы signIn() на чужой хост (open redirect). Разрешаем
// только относительные пути в пределах приложения.
function safeCallbackUrl(callbackUrl?: string): string | undefined {
  if (!callbackUrl) return undefined;
  if (!callbackUrl.startsWith("/") || callbackUrl.startsWith("//")) return undefined;
  return callbackUrl;
}

const HIGHLIGHTS = [
  "Автопроверка кода и терминальных задач — без ожидания преподавателя",
  "Лидерборд курса, дуэли 1×1 и рейтинг уровней",
  "Курсы от преподавателей вашего заведения, не общий каталог видео",
];

export async function LoginView({
  callbackUrl,
  expired = false,
}: {
  callbackUrl?: string;
  // Пришли с /session-expired: сессия протухла, объясняем, почему вход.
  expired?: boolean;
}) {
  const session = await auth();
  // Протухшая сессия (session.error) — показываем вход, а не уводим на
  // главную: иначе главная снова отправила бы сюда, и так по кругу.
  if (isUsableSession(session)) {
    redirect("/");
  }

  return (
    // Тот же приём, что и в SiteHeader: один mx-auto max-w-content
    // контейнер с px-4 sm:px-6 — единственный источник бокового отступа.
    <div className="mx-auto flex w-full max-w-content flex-1 flex-col px-4 sm:px-6 lg:flex-row">
      {/* Тот же фон, что и у формы (см. второй блок ниже) — обе половины
          визуально один и тот же блок, просто с разным содержимым, а не
          "бренд слева / продукт справа". lg:items-start — блок прижат к
          левому краю (той же границе, где у шапки начинается лого), а не
          центрирован в своей половине: иначе левый и правый блок не делят
          одну и ту же границу ширины с header. */}
      <div className="relative hidden overflow-hidden bg-surface-muted py-16 lg:flex lg:w-1/2 lg:flex-col lg:items-start lg:justify-center lg:bg-background">
        <div className="relative max-w-[35rem]">
          <h1 className="text-4xl font-semibold tracking-tight sm:text-5xl">
            Учитесь на практике, а не по видео
          </h1>
          <p className="mt-5 text-lg text-muted-foreground">
            Платформа проверяет каждое решение автоматически — код или работу в терминале, сразу
            после отправки.
          </p>
          <ul className="mt-10 flex flex-col gap-4">
            {HIGHLIGHTS.map((text) => (
              <li key={text} className="flex items-start gap-3 text-base text-foreground/90">
                <CheckCircle2 className="mt-0.5 size-5 shrink-0 text-success" />
                {text}
              </li>
            ))}
          </ul>
        </div>
      </div>

      {/* Форма — тот же фон, что и у левого блока (см. выше). Лого здесь не
          дублируем — на мобильных, где левая брендовая половина скрыта, лого
          уже видно в SiteHeader над этим блоком (рендерится один раз в
          layout.tsx для всех страниц). lg:items-end — карточка прижата к
          правому краю (той же границе, где у шапки заканчивается кнопка
          "Войти"), той же логикой, что и текст слева к левому. */}
      <div className="flex flex-1 flex-col items-center justify-center gap-8 bg-surface-muted py-16 lg:items-end lg:w-1/2 lg:bg-background">
        <div className="w-full max-w-[30rem] rounded-lg border border-border bg-surface p-8 [&_form_button]:h-11 [&_form_button]:text-base [&_form_input]:h-11 [&_form_input]:text-base [&_form_label]:text-base">
          {expired && (
            <p role="status" className="mb-5 rounded-md border border-state/30 bg-state-soft px-3.5 py-2.5 text-[13.5px]">
              Сессия истекла — войдите снова.
            </p>
          )}
          <AuthTabs callbackUrl={safeCallbackUrl(callbackUrl)} />
        </div>
      </div>
    </div>
  );
}
