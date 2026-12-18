// JsonLd — структурированные данные schema.org в <script type="application/ld+json">.
// "<" экранируется: данные (названия курсов, отзывы) приходят от людей, и
// строка "</script>" в них закрыла бы тег раньше времени.
export function JsonLd({ data }: { data: Record<string, unknown> | Record<string, unknown>[] }) {
  const json = JSON.stringify(data).replace(/</g, "\\u003c");
  return <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: json }} />;
}
