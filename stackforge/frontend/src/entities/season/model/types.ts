export interface SeasonStanding {
  place: number;
  user_id: number;
  nickname: string;
  // points — очки, заработанные внутри месяца, не карьерный тотал.
  points: number;
  solved: number;
}

export interface CurrentSeason {
  // period — "2026-09".
  period: string;
  ends_at: string;
  days_left: number;
  top: SeasonStanding[];
  // me — null, если в этом месяце ещё ничего не заработано.
  me: SeasonStanding | null;
  // title — сёгун сезона (верх лестницы сезона) и сколько суток UTC подряд,
  // считая сегодняшние, он её верх; null — в месяце никто ничего не заработал.
  title: SeasonTitle | null;
  // best — лучшее место запросившего по закрытым сезонам; null — не попадал
  // в итоги ни одного.
  best: SeasonBest | null;
}

export interface SeasonTitle {
  holder: SeasonStanding;
  held_days: number;
}

export interface SeasonBest {
  period: string;
  place: number;
}

export interface PastSeason {
  period: string;
  closed_at: string;
  // winner — null, если в сезоне никто не решил ни одной задачи.
  winner: SeasonStanding | null;
  top: SeasonStanding[];
  // me — строка запросившего в итогах сезона; null — он в сезоне ничего не
  // заработал.
  me: SeasonStanding | null;
}
