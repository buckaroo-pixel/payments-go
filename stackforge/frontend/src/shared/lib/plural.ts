/**
 * Русское склонение по числу — одна функция на проект (см. CLAUDE.md,
 * "Конвенции"), а не по месту: числительных на экранах много (места,
 * попытки, дни, студенты, задачи, курсы), и у каждого раньше была своя
 * копия этой логики.
 *
 * plural(2, ["курс", "курса", "курсов"]) === "курса"
 */
export function plural(n: number, forms: [one: string, few: string, many: string]): string {
  const mod10 = n % 10;
  const mod100 = n % 100;
  if (mod10 === 1 && mod100 !== 11) return forms[0];
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 10 || mod100 >= 20)) return forms[1];
  return forms[2];
}
