import { NotFoundScreen } from "@/shared/ui";

// 404 внутри каркаса приложения: notFound() из экранов (курс, задача,
// дуэль, профиль…) — шапка и сайдбар остаются на месте.
export default function AppNotFound() {
  return <NotFoundScreen />;
}
