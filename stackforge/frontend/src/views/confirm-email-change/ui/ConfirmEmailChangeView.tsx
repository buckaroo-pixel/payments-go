import Link from "next/link";
import { auth } from "@/auth";
import { ConfirmEmailChange } from "@/features/change-email";

// Публичная страница из письма: подтверждение работает и без входа (ссылку
// часто открывают на другом устройстве).
export async function ConfirmEmailChangeView({ token }: { token?: string }) {
  const session = await auth();
  const signedIn = !!session?.accessToken;

  return (
    <div className="mx-auto flex w-full max-w-content flex-1 flex-col items-center justify-center gap-8 bg-surface-muted px-4 py-16 sm:px-6 lg:bg-background">
      <div className="w-full max-w-sm rounded-lg border border-border bg-surface p-6">
        <h1 className="mb-4 font-mono text-lg font-bold text-foreground">Смена почты</h1>
        {token ? (
          <ConfirmEmailChange token={token} signedIn={signedIn} />
        ) : (
          <div className="flex flex-col gap-3 text-sm">
            <p className="text-muted-foreground">В ссылке нет токена — откройте её из письма целиком.</p>
            <Link href={signedIn ? "/profile?section=account" : "/"} className="text-brand hover:underline">
              {signedIn ? "К настройкам аккаунта" : "На главную"}
            </Link>
          </div>
        )}
      </div>
    </div>
  );
}
