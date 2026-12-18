"use client";

import { useState, useTransition } from "react";
import { Shuffle } from "lucide-react";
import { toast } from "sonner";
import { cn } from "cn";
import type { AvatarCatalog, AvatarChoice, AvatarSlotId } from "@/entities/avatar";
import { avatarCode, avatarPreviewUrl, isForbidden } from "@/entities/avatar/model/urls";
import { AVATAR_FRAMES, FRAME_SCALE, type AvatarFrameId } from "@/entities/avatar/model/frames";
import { Button } from "@/shared/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";
import { Eyebrow } from "@/shared/ui/kit";
import { saveAvatar } from "../api/save-avatar";

// Конструктор аватара: слева живой предпросмотр (крупно ×4 и в тех размерах,
// в которых аватар реально показывается — 32 и 64 px), справа вкладки
// слотов. Плитка варианта — весь аватар с этим вариантом, а не часть
// отдельно: так видно, как он ляжет именно на твой шлем и фон. Картинки
// рисует core-api, здесь только выбор.
// Framed — предпросмотр в рамке по рангу, как его покажет UserAvatar: рамка
// шире картинки в FRAME_SCALE раз и выступает поровну со всех сторон.
function Framed({ src, size, frame, alt = "" }: { src: string; size: number; frame: AvatarFrameId; alt?: string }) {
  const frameSize = Math.round(size * FRAME_SCALE);
  return (
    <span className="relative inline-block shrink-0" style={{ width: size, height: size }}>
      {/* eslint-disable-next-line @next/next/no-img-element -- SVG из core-api */}
      <img src={src} alt={alt} width={size} height={size} className="size-full [image-rendering:pixelated]" />
      {/* eslint-disable-next-line @next/next/no-img-element -- статическая рамка */}
      <img
        src={AVATAR_FRAMES[frame].file}
        alt=""
        aria-hidden
        className="pointer-events-none absolute top-1/2 left-1/2 max-w-none -translate-x-1/2 -translate-y-1/2"
        style={{ width: frameSize, height: frameSize }}
      />
    </span>
  );
}

export function AvatarBuilder({
  catalog,
  initial,
  frame,
}: {
  catalog: AvatarCatalog;
  initial: AvatarChoice;
  frame: AvatarFrameId;
}) {
  const [choice, setChoice] = useState<AvatarChoice>(initial);
  const [saved, setSaved] = useState<AvatarChoice>(initial);
  const [pending, startTransition] = useTransition();
  const dirty = avatarCode(choice) !== avatarCode(saved);
  const preview = avatarPreviewUrl(choice, catalog.version);

  function pick(slot: AvatarSlotId, id: string) {
    setChoice((c) => ({ ...c, [slot]: id }));
  }

  function randomize() {
    // Запрещённую пару фон/шлем перебрасываем заново — сервер её не примет.
    for (;;) {
      const next = Object.fromEntries(
        catalog.slots.map((s) => [s.id, s.variants[Math.floor(Math.random() * s.variants.length)].id]),
      ) as unknown as AvatarChoice;
      if (!isForbidden(catalog.forbid, next)) {
        setChoice(next);
        return;
      }
    }
  }

  function save() {
    startTransition(async () => {
      const res = await saveAvatar(choice);
      if (res.error) {
        toast.error(res.error);
        return;
      }
      setSaved(choice);
      toast.success("Аватар сохранён");
    });
  }

  return (
    <div className="flex flex-col gap-6 lg:flex-row lg:items-start">
      <section className="flex flex-col gap-5 rounded-lg border bg-surface p-5 lg:sticky lg:top-0 lg:w-[260px] lg:shrink-0">
        <div className="flex h-[200px] items-center justify-center">
          <Framed src={preview} size={128} frame={frame} alt="Аватар" />
        </div>
        <div className="flex items-end justify-center gap-7">
          {([64, 32] as const).map((size) => (
            <div key={size} className="flex flex-col items-center gap-3">
              <Framed src={preview} size={size} frame={frame} />
              <span className="font-mono text-[11px] text-muted-foreground">{size} px</span>
            </div>
          ))}
        </div>
        <p className="text-[13px] text-muted-foreground">
          <span className="text-foreground">{AVATAR_FRAMES[frame].label}</span> — по рангу, меняется вместе с ним.
        </p>
        <div className="flex flex-col gap-2">
          <Button onClick={save} disabled={!dirty || pending}>
            {pending ? "Сохраняем…" : "Сохранить"}
          </Button>
          <Button variant="outline" onClick={randomize} disabled={pending} className="gap-2">
            <Shuffle className="size-4" />
            Случайно
          </Button>
        </div>
      </section>

      <Tabs defaultValue={catalog.slots[0].id} className="min-w-0 flex-1">
        <TabsList>
          {catalog.slots.map((s) => (
            <TabsTrigger key={s.id} value={s.id}>
              {s.label}
            </TabsTrigger>
          ))}
        </TabsList>
        {catalog.slots.map((s) => (
          <TabsContent key={s.id} value={s.id} className="mt-4">
            <Eyebrow className="mb-3">{s.label}</Eyebrow>
            <div className="grid grid-cols-3 gap-3 sm:grid-cols-4 xl:grid-cols-5">
              {s.variants.map((v) => {
                const candidate = { ...choice, [s.id]: v.id };
                const forbidden = isForbidden(catalog.forbid, candidate);
                const selected = choice[s.id] === v.id;
                return (
                  <button
                    key={v.id}
                    type="button"
                    onClick={() => pick(s.id, v.id)}
                    disabled={forbidden}
                    aria-pressed={selected}
                    title={forbidden ? "Шлем теряется на этом фоне — смените фон или цвет шлема" : v.label}
                    className={cn(
                      "flex flex-col items-center gap-2 rounded-md border bg-surface p-3 transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:opacity-40",
                      selected && "border-brand bg-brand-soft hover:bg-brand-soft",
                    )}
                  >
                    {/* eslint-disable-next-line @next/next/no-img-element -- плитка варианта, SVG из core-api */}
                    <img
                      src={avatarPreviewUrl(candidate, catalog.version)}
                      alt=""
                      width={64}
                      height={64}
                      loading="lazy"
                      className="size-16 rounded [image-rendering:pixelated]"
                    />
                    <span className={cn("text-center text-[12.5px]", selected ? "text-brand" : "text-muted-foreground")}>{v.label}</span>
                  </button>
                );
              })}
            </div>
          </TabsContent>
        ))}
      </Tabs>
    </div>
  );
}
