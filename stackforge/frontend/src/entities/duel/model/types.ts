export type DuelMode = "friendly" | "ranked";
export type DuelStatus = "pending" | "active" | "finished" | "declined" | "cancelled" | "expired";
export type DuelFinishReason = "solved" | "conceded" | "timeout";
export type DuelEventType = "challenged" | "accepted" | "started" | "solved" | "conceded" | "timeout" | "finished" | "declined" | "cancelled" | "expired";

export const duelModeLabel: Record<DuelMode, string> = {
  friendly: "дружеская",
  ranked: "рейтинговая",
};

export const duelStatusLabel: Record<DuelStatus, string> = {
  pending: "ожидает ответа",
  active: "идёт гонка",
  finished: "завершена",
  declined: "отклонена",
  cancelled: "отменена",
  expired: "истекла",
};

export interface Duel {
  id: number;
  task_id: number;
  challenger_id: number;
  opponent_id: number;
  mode: DuelMode;
  status: DuelStatus;
  winner_id?: number;
  created_at: string;
  // Серверное время позволяет обоим браузерам показывать один отсчёт,
  // даже если локальные часы немного расходятся.
  server_time: string;
  invite_expires_at?: string;
  started_at?: string;
  finished_at?: string;
  rematch_of_id?: number;
  finish_reason?: DuelFinishReason;
  // expires_at — дедлайн гонки (startedAt + 30 мин), только для активной
  // дуэли — см. backend, duelshttp.NewDTO.
  expires_at?: string;
  challenger_name: string;
  opponent_name: string;
  // Ники — адрес публичного профиля; пусто, если участника больше нет.
  challenger_nickname: string;
  opponent_nickname: string;
}

// DuelListItem — строка /duels/mine: дуэль глазами зрителя. task_title —
// название задачи (нет, если задача удалена); my_rating_delta — изменение
// рейтинга зрителя, только у рейтинговой дуэли с победителем.
export interface DuelListItem extends Duel {
  task_title?: string;
  my_rating_delta?: number;
}

export interface DuelDan {
  dan: number;
  virtue: string;
}

// DuelProgress — только фракция пройденных тестов, никогда какие именно
// (см. backend, duelshttp.progressView) — полоса соперника не должна
// выдавать код или список проваленных тестов.
export interface DuelProgress {
  passed: number;
  total: number;
}

// DuelEloStake — предсказанная дельта для каждой стороны, ЕСЛИ она победит
// прямо сейчас, по текущим рейтингам — только ranked, только пока исход ещё
// не решён (pending/active, см. backend, duelshttp.eloStakeView).
export interface DuelEloStake {
  challenger_if_win: number;
  opponent_if_win: number;
}

export interface DuelPresence {
  online: boolean;
  last_seen_at?: string;
}

export interface DuelEvent {
  type: DuelEventType;
  actor_id?: number;
  at: string;
}

// DuelRoom — GET /duels/{id}: то же самое + рейтинг/дан обеих сторон, счёт
// гонки и ставка/снимок Эло, только для комнаты дуэли (см. backend,
// duelshttp.roomView) — список /duels/mine этого не отдаёт (там это никому
// не нужно, N+1 по рейтингам/прогрессу ради списка того не стоит).
export interface DuelRoom extends Duel {
  challenger_rating: number;
  opponent_rating: number;
  challenger_dan?: DuelDan;
  opponent_dan?: DuelDan;
  // Прогресс — undefined, если по этой дуэли от участника ещё не было сдач.
  challenger_progress?: DuelProgress;
  opponent_progress?: DuelProgress;
  elo_stake?: DuelEloStake;
  // Снимок рейтинга — появляется только после finished/expired у ranked-дуэли
  // с победителем (ничья снимка не пишет, см. backend).
  challenger_rating_before?: number;
  challenger_rating_after?: number;
  opponent_rating_before?: number;
  opponent_rating_after?: number;
  challenger_presence: DuelPresence;
  opponent_presence: DuelPresence;
  events: DuelEvent[];
  rematch?: Duel;
}
