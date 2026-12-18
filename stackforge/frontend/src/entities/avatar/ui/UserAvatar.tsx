import { cn } from "cn";
import { AVATAR_FRAMES, FRAME_SCALE, isAvatarFrameId } from "../model/frames";
import { userAvatarFrameUrl, userAvatarUrl } from "../model/urls";

// Аватар-кабуто пользователя в рамке по рангу. Размеры кратны сетке 32×32,
// поэтому пиксели остаются ровными; pixelated —
// без сглаживания. Рамка — картинка поверх: шире аватара в FRAME_SCALE раз
// и выступает за него поровну со всех сторон. По горизонтали под выступ
// оставлено поле (mx), чтобы рамка не наезжала на ник рядом и не
// обрезалась у края; по вертикали — нет, иначе строки списков выросли бы. frame — id рамки, если он уже известен
// (свой аватар из /me); иначе рамку отдаёт прокси по id пользователя.
export function UserAvatar({
  userId,
  size = 32,
  version,
  frame,
  alt = "",
  className,
}: {
  userId: number;
  size?: 32 | 64 | 96;
  version?: string;
  frame?: string;
  alt?: string;
  className?: string;
}) {
  const frameSize = Math.round(size * FRAME_SCALE);
  const frameSrc = frame && isAvatarFrameId(frame) ? AVATAR_FRAMES[frame].file : userAvatarFrameUrl(userId);
  return (
    <span
      className={cn(
        "relative inline-block shrink-0",
        size === 32 ? "mx-2 size-8" : size === 64 ? "mx-[15px] size-16" : "mx-[23px] size-24",
        className,
      )}
    >
      {/* eslint-disable-next-line @next/next/no-img-element -- SVG из core-api через прокси, оптимизатор картинок тут не нужен */}
      <img
        src={userAvatarUrl(userId, version)}
        alt={alt}
        width={size}
        height={size}
        loading="lazy"
        className="size-full bg-muted [image-rendering:pixelated]"
      />
      {/* eslint-disable-next-line @next/next/no-img-element -- статическая рамка, свой размер под холст */}
      <img
        src={frameSrc}
        alt=""
        aria-hidden
        width={frameSize}
        height={frameSize}
        loading="lazy"
        className="pointer-events-none absolute top-1/2 left-1/2 max-w-none -translate-x-1/2 -translate-y-1/2"
        style={{ width: frameSize, height: frameSize }}
      />
    </span>
  );
}
