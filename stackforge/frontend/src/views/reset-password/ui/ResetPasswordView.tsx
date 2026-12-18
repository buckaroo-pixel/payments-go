import Link from "next/link";
import { ResetPasswordForm } from "@/features/reset-password";

export function ResetPasswordView({ token }: { token?: string }) {
  return (
    <div className="mx-auto flex w-full max-w-content flex-1 flex-col items-center justify-center gap-8 bg-surface-muted px-4 py-16 sm:px-6 lg:bg-background">
      <div className="w-full max-w-sm rounded-lg border border-border bg-surface p-6">
        <h1 className="mb-1 text-lg font-semibold text-foreground">Новый пароль</h1>
        {token ? (
          <>
            <p className="mb-5 text-sm text-muted-foreground">Задайте новый пароль для входа.</p>
            <ResetPasswordForm token={token} />
          </>
        ) : (
          <p className="text-sm text-muted-foreground">
            Ссылка недействительна.{" "}
            <Link href="/forgot-password" className="text-foreground hover:underline">
              Запросите новую
            </Link>
            .
          </p>
        )}
      </div>
    </div>
  );
}
