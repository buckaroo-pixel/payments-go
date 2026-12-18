// Рамки аватара по рангу (backend internal/avatar, FrameFor): восемь рамок
// на 17 рангов (10–1 кю, 1–7 дан): 4–3 кю — медная, 2–1 кю — нефритовая,
// 4–5 дан — золотая, 6 дан — золотая с красным лаком. Файлы — public/avatar-frames,
// исходники в полном размере — docs/brand/avatar-frames. Картинки приведены
// к общему холсту 256×256: аватар занимает центральный квадрат 176 px, край
// рамки ложится на его границу, поэтому рамка шире аватара в FRAME_SCALE раз
// и выступает за него поровну со всех сторон.

export type AvatarFrameId = "wood" | "bamboo" | "copper" | "jade" | "steel" | "gold" | "goldred" | "dragon";

export const AVATAR_FRAMES: Record<AvatarFrameId, { file: string; label: string }> = {
  wood: { file: "/avatar-frames/frame-1-wood-kyu10-8.webp", label: "Деревянная рамка" },
  bamboo: { file: "/avatar-frames/frame-2-bamboo-kyu7-5.webp", label: "Бамбуковая рамка" },
  copper: { file: "/avatar-frames/frame-3-copper-kyu4-3.webp", label: "Медная рамка" },
  jade: { file: "/avatar-frames/frame-4-jade-kyu2-1.webp", label: "Нефритовая рамка" },
  steel: { file: "/avatar-frames/frame-5-steel-dan1-3.webp", label: "Стальная рамка с сапфирами" },
  gold: { file: "/avatar-frames/frame-6-gold-dan4-5.webp", label: "Золотая рамка с сакурой" },
  goldred: { file: "/avatar-frames/frame-7-gold-red-dan6.webp", label: "Золотая рамка с красным лаком" },
  dragon: { file: "/avatar-frames/frame-8-dragon-dan7.webp", label: "Рамка с драконами" },
};

/** Во сколько раз рамка больше аватара (холст 256 / квадрат аватара 176). */
export const FRAME_SCALE = 256 / 176;

export function isAvatarFrameId(v: string): v is AvatarFrameId {
  return v in AVATAR_FRAMES;
}
