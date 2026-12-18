import { MissionsView } from "@/views/missions";
import { parseCatalogParams } from "@/entities/task";

// Фильтр и порядок каталога — в адресе (?q=, ?branch=, ?tags=,
// ?difficulty=, ?status=, ?level= | ?tier=, ?sort=), чтобы ссылка и
// «назад» открывали тот же срез. Незнакомые значения молча сбрасываются
// (см. parseCatalogParams): весь каталог «по твоему уровню».
export default async function Page({ searchParams }: PageProps<"/missions">) {
  const { filter, sort } = parseCatalogParams(await searchParams);
  return <MissionsView filter={filter} sort={sort} />;
}
