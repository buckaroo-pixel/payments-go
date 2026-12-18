import { auth } from "@/auth";
import { getUserAvatarFrame } from "@/entities/avatar/server";
import { AVATAR_FRAMES, isAvatarFrameId } from "@/entities/avatar/model/frames";

// Рамка аватара пользователя по рангу: core-api отдаёт id рамки, отсюда —
// переадресация на статический файл (он кэшируется браузером надолго, а сама
// переадресация — минуту: рамка меняется с ростом ранга).
export async function GET(_req: Request, { params }: { params: Promise<{ id: string }> }) {
  const session = await auth();
  if (!session?.accessToken) return new Response(null, { status: 401 });
  const { id } = await params;
  if (!/^\d+$/.test(id)) return new Response(null, { status: 404 });
  let frame: string;
  try {
    frame = (await getUserAvatarFrame(session.accessToken, id)).frame;
  } catch {
    return new Response(null, { status: 404 });
  }
  const file = isAvatarFrameId(frame) ? AVATAR_FRAMES[frame].file : AVATAR_FRAMES.wood.file;
  return new Response(null, {
    status: 302,
    // Адрес относительный: req.url внутри контейнера — внутренний адрес
    // web, браузер по нему не достучится.
    headers: { Location: file, "Cache-Control": "private, max-age=60" },
  });
}
