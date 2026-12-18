import Link from "next/link";
import { ForgotPasswordForm } from "@/features/forgot-password";

export function ForgotPasswordView() {
  return (
    <div className="mx-auto flex w-full max-w-content flex-1 flex-col items-center justify-center gap-8 bg-surface-muted px-4 py-16 sm:px-6 lg:bg-background">
      <div className="w-full max-w-sm rounded-lg border border-border bg-surface p-6">
        <h1 className="mb-1 text-lg font-semibold text-foreground">Восстановление пароля</h1>
        <p className="mb-5 text-sm text-muted-foreground">
          Укажите email — пришлём ссылку для сброса пароля.
        </p>
        <ForgotPasswordForm />
        <Link
          href="/login"
          className="mt-5 block text-center text-sm text-muted-foreground hover:text-foreground"
        >
          Вернуться ко входу
        </Link>
      </div>
    </div>
  );
}
