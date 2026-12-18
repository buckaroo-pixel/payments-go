import Link from "next/link";
import { cn } from "cn";
import { requireSession } from "@/shared/session";
import { getMe, profileHref, type Me } from "@/entities/user";
import { RankBadge } from "@/entities/rank";
import { avatarCode, UserAvatar } from "@/entities/avatar";
import { ProfileForm } from "@/features/update-profile";
import { ChangePasswordForm } from "@/features/change-password";
import { ChangeEmailForm } from "@/features/change-email";
import { DeleteAccountSection } from "@/features/delete-account";
import { SessionList } from "@/features/manage-sessions";
import { getPendingEmailChange, listAccountSessions, type AccountSession } from "@/entities/account-session";
import { ResendVerificationButton } from "@/features/verify-email";
import { NotificationSettingsForm } from "@/features/manage-notifications";
import { getNotificationSettings } from "@/entities/notification";
import { ThemeToggle } from "@/features/theme-toggle";
import { PageContainer } from "@/shared/ui";
import { Eyebrow } from "@/shared/ui/kit";
import { Button } from "@/shared/ui/button";
import { SETTINGS_SECTIONS, type SettingsSectionId } from "../model/sections";

// Экран настроек: слева (на узких — полосой сверху) список разделов, справа
// карточка открытого раздела. Раздел — в адресе, переключение — обычные
// ссылки без клиентского состояния.
export async function SettingsView({ section }: { section: SettingsSectionId }) {
  const session = await requireSession();
  // Данные разделов грузятся только для открытого: сессии и ожидающая смена
  // почты нужны лишь на «Безопасности» и «Аккаунте».
  const [me, pendingEmail, sessions, notificationSettings] = await Promise.all([
    getMe(session.accessToken),
    section === "account" ? getPendingEmailChange(session.accessToken).catch(() => null) : Promise.resolve(null),
    section === "security" ? listAccountSessions(session.accessToken) : Promise.resolve(null),
    section === "notifications" ? getNotificationSettings(session.accessToken) : Promise.resolve(null),
  ]);
  const current = SETTINGS_SECTIONS.find((s) => s.id === section) ?? SETTINGS_SECTIONS[0];
  // Разделы, где что-то требует внимания, помечаются точкой state: нет имени
  // или фамилии (профиль не сохранится), почта не подтверждена.
  const attention: Partial<Record<SettingsSectionId, string>> = {};
  if (!me.first_name || !me.last_name) attention.profile = "укажите имя и фамилию";
  if (!me.email_verified) attention.account = "почта не подтверждена";

  return (
    <PageContainer>
      <div className="flex flex-[1_0_auto] flex-col overflow-hidden rounded-md border border-t-2 border-t-brand bg-card md:min-h-0 md:flex-1 md:flex-row md:items-stretch">
        <nav
          aria-label="Разделы настроек"
          className="flex shrink-0 gap-1 overflow-x-auto border-b p-2 md:w-56 md:flex-col md:overflow-visible md:border-b-0 md:border-r"
        >
          {SETTINGS_SECTIONS.map((s) => {
            const on = s.id === section;
            const Icon = s.icon;
            return (
              <Link
                key={s.id}
                href={s.id === "profile" ? "/profile" : `/profile?section=${s.id}`}
                aria-current={on ? "page" : undefined}
                className={cn(
                  "flex h-10 shrink-0 items-center gap-2.5 rounded-md px-3 text-[14px] transition-colors",
                  on ? "bg-brand-soft text-brand" : "text-muted-foreground hover:bg-muted hover:text-foreground",
                )}
              >
                <Icon className="size-4" />
                {s.label}
                {attention[s.id] && (
                  <span className="ml-auto size-1.5 shrink-0 rounded-full bg-state" role="img" aria-label={attention[s.id]} title={attention[s.id]} />
                )}
              </Link>
            );
          })}
        </nav>

        <div className="flex min-w-0 flex-1 flex-col md:overflow-y-auto">
          {/* Профиль занимает всю высоту (редактор «о себе» тянется и прокручивается сам), остальные разделы растут по содержимому. */}
          <div className={cn("flex flex-col gap-6 p-6", section === "profile" && "flex-1 md:min-h-0")}>
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="flex flex-col gap-1.5">
                <Eyebrow tone="brand">настройки</Eyebrow>
                <h2 className="font-mono text-[21px] font-bold tracking-tight">{current.label}</h2>
                <p className="text-sm text-muted-foreground">{current.description}</p>
              </div>
              {section === "profile" && (
                <Button asChild variant="outline" size="sm">
                  <Link href={profileHref(me.nickname)}>Публичный профиль →</Link>
                </Button>
              )}
            </div>

            {section === "profile" && <ProfileSection me={me} />}
            {section === "account" && <AccountSection me={me} pendingEmail={pendingEmail} />}
            {section === "security" && <SecuritySection sessions={sessions ?? []} />}
            {section === "notifications" && notificationSettings && (
              <NotificationSettingsForm
                categories={notificationSettings.categories}
                emailConfigured={notificationSettings.email_configured}
                emailVerified={me.email_verified}
                emailMode={notificationSettings.email_mode}
              />
            )}
            {section === "appearance" && <AppearanceSection />}
          </div>
        </div>
      </div>
    </PageContainer>
  );
}

function ProfileSection({ me }: { me: Me }) {
  return (
    <>
      <div className="relative flex flex-wrap items-center gap-4 rounded-md border bg-muted/40 p-4 pr-40">
        <UserAvatar userId={me.id} size={64} version={avatarCode(me.avatar)} frame={me.avatar.frame} alt="Ваш аватар" />
        <div className="flex min-w-0 flex-1 flex-col gap-1.5">
          <span className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
            <RankBadge rank={me.rank} />
            {me.rank.points} очков
            {me.dan ? (
              <span className="inline-flex items-center rounded border border-brand/40 px-2 py-0.5 font-mono text-xs text-brand">
                {me.dan.dan} дан
              </span>
            ) : null}
          </span>
          <p className="text-xs text-muted-foreground">Аватар — шлем-кабуто, рамка зависит от ранга.</p>
        </div>
        {/* Правый верхний угол блока аватара. */}
        <Button asChild variant="outline" size="sm" className="absolute right-3 top-3">
          <Link href="/profile/avatar">Собрать шлем</Link>
        </Button>
      </div>
      <ProfileForm me={me} />
    </>
  );
}

function AccountSection({ me, pendingEmail }: { me: Me; pendingEmail: string | null }) {
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-2 rounded-md border bg-muted/40 p-4 text-sm">
        <Eyebrow>вход</Eyebrow>
        <p className="text-muted-foreground">
          Войти можно по почте или по никнейму <span className="font-mono text-foreground">@{me.nickname}</span>. Никнейм меняется в разделе «Профиль».
        </p>
      </div>

      <div className="flex flex-col gap-3">
        <div className="flex flex-col gap-2 rounded-md border bg-muted/40 p-4 text-sm">
          <Eyebrow>почта</Eyebrow>
          <p className="font-mono text-foreground">
            {me.email} {me.email_verified ? <span className="font-sans text-success">· подтверждена</span> : null}
          </p>
          {/* Неподтверждённая почта ничего не блокирует — только тихая пометка. */}
          {!me.email_verified && (
            <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span className="text-state">Почта не подтверждена</span>
              <ResendVerificationButton />
            </p>
          )}
        </div>
        <ChangeEmailForm currentEmail={me.email} pendingEmail={pendingEmail} />
      </div>

      <DeleteAccountSection />
    </div>
  );
}

function SecuritySection({ sessions }: { sessions: AccountSession[] }) {
  return (
    <div className="flex flex-col gap-8">
      <section className="flex flex-col gap-3">
        <Eyebrow>пароль</Eyebrow>
        <ChangePasswordForm />
      </section>
      <section className="flex flex-col gap-3">
        <div className="flex flex-col gap-1">
          <Eyebrow>устройства</Eyebrow>
          <p className="text-sm text-muted-foreground">Где выполнен вход в ваш аккаунт. Незнакомое устройство можно завершить; смена пароля завершает все чужие сессии сразу.</p>
        </div>
        <SessionList sessions={sessions} />
      </section>
    </div>
  );
}

function AppearanceSection() {
  return (
    <div className="flex items-center justify-between gap-4 rounded-md border bg-muted/40 p-4">
      <div className="flex flex-col gap-1">
        <span className="text-sm text-foreground">Тема интерфейса</span>
        <span className="text-xs text-muted-foreground">Тумблер фиксирует выбор; по умолчанию — как в системе.</span>
      </div>
      <ThemeToggle />
    </div>
  );
}
