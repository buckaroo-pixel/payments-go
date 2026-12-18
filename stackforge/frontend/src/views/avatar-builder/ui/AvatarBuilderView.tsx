import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { requireSession } from "@/shared/session";
import { getMe } from "@/entities/user";
import { getAvatarCatalog } from "@/entities/avatar/server";
import { isAvatarFrameId } from "@/entities/avatar";
import { AvatarBuilder } from "@/features/build-avatar";
import { PageContainer, PageHeader } from "@/shared/ui";
import { Button } from "@/shared/ui/button";

export async function AvatarBuilderView() {
  const session = await requireSession();
  const [me, catalog] = await Promise.all([getMe(session.accessToken), getAvatarCatalog(session.accessToken)]);
  const { background, helmet, lower, crest, frame } = me.avatar;
  const choice = { background, helmet, lower, crest };

  return (
    <PageContainer className="mx-auto max-w-5xl">
      <Button asChild variant="outline" size="sm" className="mb-4 w-fit gap-1.5">
        <Link href="/profile">
          <ArrowLeft className="size-3.5" />
          Профиль
        </Link>
      </Button>
      <PageHeader description="Шлем собирается из частей: фон, цвет шлема, защита лица и гребень. Так вас узнают в лидерборде, потоке и дуэлях." />
      <AvatarBuilder
        catalog={catalog}
        initial={choice}
        frame={isAvatarFrameId(frame) ? frame : "wood"}
      />
    </PageContainer>
  );
}
