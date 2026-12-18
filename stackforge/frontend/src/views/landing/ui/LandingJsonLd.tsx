import { JsonLd } from "@/shared/seo/JsonLd";
import { SITE_DESCRIPTION, SITE_NAME, absoluteUrl } from "@/shared/seo/site";
import { QUESTIONS } from "../model/faq";

// Структурированные данные лендинга (schema.org): организация, сайт, программный
// продукт и частые вопросы — для расширенных сниппетов и графа знаний поисковиков.
// Только то, что реально есть на странице: ни цен, ни рейтингов платформы, которых
// мы не показываем.
export function LandingJsonLd() {
  const url = absoluteUrl("/");
  return (
    <JsonLd
      data={[
        {
          "@context": "https://schema.org",
          "@type": "Organization",
          "@id": `${url}#organization`,
          name: SITE_NAME,
          url,
          logo: absoluteUrl("/brand/png/favicon-192.png"),
          description: SITE_DESCRIPTION,
        },
        {
          "@context": "https://schema.org",
          "@type": "WebSite",
          "@id": `${url}#website`,
          name: SITE_NAME,
          url,
          inLanguage: "ru",
          publisher: { "@id": `${url}#organization` },
        },
        {
          "@context": "https://schema.org",
          "@type": "SoftwareApplication",
          name: SITE_NAME,
          applicationCategory: "EducationalApplication",
          operatingSystem: "Web",
          description: SITE_DESCRIPTION,
          url,
          inLanguage: "ru",
          publisher: { "@id": `${url}#organization` },
        },
        {
          "@context": "https://schema.org",
          "@type": "FAQPage",
          mainEntity: QUESTIONS.map((f) => ({
            "@type": "Question",
            name: f.q,
            acceptedAnswer: { "@type": "Answer", text: f.a },
          })),
        },
      ]}
    />
  );
}
