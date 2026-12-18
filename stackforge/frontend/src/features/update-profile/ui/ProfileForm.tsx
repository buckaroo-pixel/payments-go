"use client";

import { useActionState, useEffect, useRef, useState, useTransition } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { toast } from "sonner";
import { Dices, TriangleAlert } from "lucide-react";
import { updateProfile, type UpdateProfileState } from "../api/update-profile";
import { suggestNickname } from "../api/suggest-nickname";
import type { Me } from "@/entities/user";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { LeaveGuard } from "@/shared/ui/LeaveGuard";
import { MarkdownEditor } from "@/shared/ui/MarkdownEditor";

const BIO_MAX = 2000;
const NICK_MAX = 32;
// Тот же формат, что usersdomain.ValidateNickname на сервере.
const NICK_RE = /^[\p{L}\p{N}_.-]{3,32}$/u;
const dateFmt = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

interface Fields {
  nickname: string;
  first_name: string;
  last_name: string;
  bio: string;
}

function fieldsOf(me: Me): Fields {
  return { nickname: me.nickname, first_name: me.first_name, last_name: me.last_name, bio: me.bio };
}

function readFields(form: HTMLFormElement): Fields {
  const f = new FormData(form);
  const get = (k: string) => String(f.get(k) ?? "");
  return { nickname: get("nickname").trim(), first_name: get("first_name").trim(), last_name: get("last_name").trim(), bio: get("bio").trim() };
}

// Форма публичного профиля. «Сохранить» активна, только когда что-то
// изменено; есть «Отменить изменения»; пока форма не сохранена, браузер
// предупреждает при закрытии вкладки и переходе по ссылке (LeaveGuard). После сохранения поля пересоздаются
// (key) от сохранённых значений — baseline для сравнения всегда актуален.
export function ProfileForm({ me }: { me: Me }) {
  const [state, formAction, pending] = useActionState<UpdateProfileState, FormData>(withKeptForm(updateProfile), {});
  const current = state.me ?? me;
  const baseline = fieldsOf(current);

  const formRef = useRef<HTMLFormElement>(null);
  const [dirty, setDirty] = useState(false);
  // Текущее значение ника — для счётчика и проверки формата на лету.
  const [nick, setNick] = useState(baseline.nickname);
  const nickRef = useRef<HTMLInputElement>(null);
  const [suggesting, startSuggest] = useTransition();
  // Ник можно менять раз в 30 дней: пока срок не вышел, поле только для чтения.
  const nickLockedUntil = current.nickname_changeable_at ? new Date(current.nickname_changeable_at) : null;
  // Версия полей: растёт при сохранении и отмене — поля (в том числе
  // редактор «о себе») пересоздаются со значениями baseline.
  const [version, setVersion] = useState(0);
  // Успешное сохранение разбираем прямо при рендере (а не в эффекте): сброс
  // dirty и пересоздание полей — производные от нового состояния.
  const [handledState, setHandledState] = useState<UpdateProfileState>(state);
  if (state !== handledState) {
    setHandledState(state);
    if (state.me && !state.error) {
      setDirty(false);
      setNick(state.me.nickname);
      setVersion((v) => v + 1);
    }
  }

  useEffect(() => {
    if (state.error) toast.error(state.error);
    else if (state.me) toast.success("Профиль обновлён");
  }, [state]);

  // overrides — свежее значение, которого в DOM ещё нет (правка из панели
  // форматирования редактора применяется после перерисовки).
  function recompute(overrides?: Partial<Fields>) {
    if (!formRef.current) return;
    const now = { ...readFields(formRef.current), ...overrides };
    setDirty((Object.keys(now) as (keyof Fields)[]).some((k) => now[k] !== baseline[k].trim()));
  }

  function generateNick() {
    startSuggest(async () => {
      const next = await suggestNickname();
      if (!next) {
        toast.error("Не удалось подобрать никнейм, попробуйте ещё раз");
        return;
      }
      if (nickRef.current) nickRef.current.value = next;
      setNick(next);
      recompute({ nickname: next });
    });
  }

  function cancel() {
    setNick(baseline.nickname);
    setDirty(false);
    setVersion((v) => v + 1);
  }

  const namesMissing = !current.first_name || !current.last_name;

  return (
    <form ref={formRef} action={formAction} onInput={() => recompute()} className="flex min-h-0 flex-1 flex-col gap-5">
      <LeaveGuard active={dirty} />
      {namesMissing && (
        <div className="flex items-start gap-2.5 rounded-md border border-state/40 bg-state-soft p-3 text-sm">
          <TriangleAlert className="mt-0.5 size-4 shrink-0 text-state" />
          <p>Укажите имя и фамилию: они показываются в сайдбаре, журнале потока и ведомости. Без них профиль не сохранится.</p>
        </div>
      )}
      <div key={version} className="flex min-h-0 flex-1 flex-col gap-5">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <Label htmlFor="first_name" className="mb-1">
              Имя
            </Label>
            <Input id="first_name" name="first_name" defaultValue={baseline.first_name} required maxLength={64} autoComplete="given-name" />
          </div>
          <div>
            <Label htmlFor="last_name" className="mb-1">
              Фамилия
            </Label>
            <Input id="last_name" name="last_name" defaultValue={baseline.last_name} required maxLength={64} autoComplete="family-name" />
          </div>
        </div>
        <div>
          <Label htmlFor="nickname" className="mb-1">
            Никнейм
          </Label>
          <div className="flex gap-2">
            <div className="relative min-w-0 flex-1">
              <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 font-mono text-sm text-muted-foreground">@</span>
              <Input
                ref={nickRef}
                id="nickname"
                name="nickname"
                defaultValue={baseline.nickname}
                onChange={(e) => setNick(e.target.value.trim())}
                readOnly={nickLockedUntil !== null}
                maxLength={NICK_MAX}
                autoCapitalize="none"
                spellCheck={false}
                autoComplete="username"
                aria-invalid={nick !== baseline.nickname && !NICK_RE.test(nick)}
                className="pl-7 pr-14 font-mono"
              />
              <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 font-mono text-xs text-muted-foreground">
                {nick.length}/{NICK_MAX}
              </span>
            </div>
            <Button type="button" variant="outline" onClick={generateNick} disabled={nickLockedUntil !== null || suggesting}>
              <Dices className="size-4" />
              {suggesting ? "Подбираем…" : "Придумать"}
            </Button>
          </div>
          {nickLockedUntil ? (
            <p className="mt-1 text-xs text-muted-foreground">Ник можно менять раз в 30 дней — следующая смена {dateFmt.format(nickLockedUntil)}.</p>
          ) : nick !== baseline.nickname && !NICK_RE.test(nick) ? (
            <p className="mt-1 text-xs text-destructive">3–32 символа: буквы, цифры, «_», «.», «-»; без пробелов и «@».</p>
          ) : (
            <p className="mt-1 text-xs text-muted-foreground">
              Виден в комментариях, дуэлях и лидерборде, годится для входа вместо email. Менять можно раз в 30 дней.
            </p>
          )}
        </div>
        <div className="flex min-h-52 flex-1 flex-col">
          <Label htmlFor="bio" className="mb-1">
            О себе
          </Label>
          <MarkdownEditor
            name="bio"
            defaultValue={baseline.bio}
            maxLength={BIO_MAX}
            minRows={8}
            fill
            expandable
            placeholder={"Чем занимаетесь, что изучаете, чем интересны.\n\nМожно оформлять: **жирный**, списки, ссылки, код."}
            onValueChange={(v) => recompute({ bio: v.trim() })}
          />
        </div>
      </div>

      {/* Подвал блока: кнопки внизу, на всю ширину карточки (поля карточки гасим отрицательными). */}
      <div className="-mx-6 -mb-6 mt-auto flex flex-wrap items-center gap-3 border-t px-6 py-4">
        <Button type="submit" disabled={pending || !dirty}>
          {pending ? "Сохраняем…" : "Сохранить"}
        </Button>
        <Button type="button" variant="ghost" disabled={pending || !dirty} onClick={cancel}>
          Отменить изменения
        </Button>
        {dirty && <span className="font-mono text-xs text-muted-foreground">Есть несохранённые изменения</span>}
      </div>
    </form>
  );
}
