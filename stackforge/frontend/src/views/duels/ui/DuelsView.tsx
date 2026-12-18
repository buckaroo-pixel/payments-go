import { requireSession } from "@/shared/session";
import { listMyDuels } from "@/entities/duel";
import { getMe } from "@/entities/user";
import { listDuelTasks } from "@/entities/task";
import { DuelList } from "@/widgets/duel-list";
import { PageContainer, PageHeader } from "@/shared/ui";
import { Card } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { ChallengeUserDialog } from "@/features/challenge-to-duel";

function Stat({ label, value, accent }: { label: string; value: string; accent?: boolean }) {
  return (
    <div className="px-4 py-3">
      <Eyebrow className="mb-1.5">{label}</Eyebrow>
      <div className={accent ? "font-mono text-[17px] leading-none text-brand md:text-[21px]" : "font-mono text-[17px] leading-none md:text-[21px]"}>
        {value}
      </div>
    </div>
  );
}

export async function DuelsView({ cursor }: { cursor?: string }) {
  const session = await requireSession();
  const [duels, me, tasks] = await Promise.all([
    listMyDuels(session.accessToken, cursor),
    getMe(session.accessToken),
    listDuelTasks(session.accessToken),
  ]);

  return (
    <PageContainer className="mx-auto max-w-3xl">
      <PageHeader
        description="Гонка один на один на общей задаче: найдите соперника по нику и отправьте вызов."
        actions={duels.total_count > 0 ? <ChallengeUserDialog currentUserId={me.id} tasks={tasks} /> : undefined}
      />
      {duels.total_count > 0 && (
        <Card className="mb-6">
          <div className={me.dan ? "grid grid-cols-3 divide-x" : "grid grid-cols-2 divide-x"}>
            <Stat label="рейтинг Эло" value={String(me.duel_rating)} />
            {me.dan && <Stat label="ранг" value={`${me.dan.dan} дан`} accent />}
            <Stat label="победы — поражения" value={`${me.duel_wins} — ${me.duel_losses}`} />
          </div>
        </Card>
      )}
      <DuelList
        duels={duels}
        currentUserId={me.id}
        emptyAction={duels.total_count === 0 ? <ChallengeUserDialog currentUserId={me.id} tasks={tasks} /> : undefined}
      />
    </PageContainer>
  );
}
