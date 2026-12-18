import Link from "next/link";
import { UserAvatar } from "@/entities/avatar";
import { profileHref } from "@/entities/user";
import { Badge } from "@/shared/ui/badge";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { duelModeLabel, type DuelListItem } from "@/entities/duel";
import { DuelResponseButtons } from "@/features/respond-to-duel";


// Название задачи приходит в строке /duels/mine (task_title); «#id» — только
// если задачи больше нет.
export function DuelChallengeCard({ duel }: { duel: DuelListItem }) {
  return (
    <Card>
      <CardContent className="p-4">
        <Eyebrow tone="state" className="mb-3">
          вызов на поединок
        </Eyebrow>
        <div className="flex items-center gap-3">
          <UserAvatar userId={duel.challenger_id} />
          <div className="min-w-0 flex-1">
            {duel.challenger_nickname ? (
              <Link href={profileHref(duel.challenger_nickname)} className="block truncate font-mono text-[13.5px] hover:text-brand hover:underline">
                @{duel.challenger_nickname}
              </Link>
            ) : (
              <div className="truncate font-mono text-[13.5px]">{duel.challenger_name}</div>
            )}
          </div>
          <Badge variant="outline" className="border-state font-mono text-[11px] font-normal text-state">
            ждёт
          </Badge>
        </div>
        <p className="mt-3 font-mono text-[11.5px] text-muted-foreground">
          {duelModeLabel[duel.mode]} ·{" "}
          <Link href={`/missions/${duel.task_id}`} className="hover:underline">
            {duel.task_title ?? `задача #${duel.task_id}`}
          </Link>
        </p>
        <div className="mt-3.5">
          <DuelResponseButtons duelId={duel.id} canRespond canCancel={false} acceptVariant="secondary" size="default" />
        </div>
      </CardContent>
    </Card>
  );
}
