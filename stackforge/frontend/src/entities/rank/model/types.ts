export interface Rank {
  kyu: number;
  points: number;
  virtue: string;
  next_threshold?: number;
}

// Dan — продолжение Rank после вершины кю-лестницы, по рейтингу дуэлей;
// отсутствует, пока рейтинг ниже 1-го дана (см. entities/user, Me.dan).
export interface Dan {
  dan: number;
  virtue: string;
  next_threshold?: number;
}
