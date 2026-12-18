import { SiteHeader } from "@/widgets/site-header";
import { Hero } from "./Hero";
import { FeatureTicker } from "./FeatureTicker";
import { HowItWorks } from "./HowItWorks";
import { Audiences } from "./Audiences";
import { TeacherSection } from "./TeacherSection";
import { PlatformGrid } from "./PlatformGrid";
import { Faq } from "./Faq";
import { FinalCta } from "./FinalCta";
import { LandingFooter } from "./LandingFooter";
import { LandingJsonLd } from "./LandingJsonLd";
import { AuthSheetProvider } from "@/widgets/auth-sheet";

// Публичный маркетинговый лендинг для незалогиненных посетителей — "/"
// отдаёт его вместо редиректа на /login (см. src/app/page.tsx и
// src/proxy.ts). Залогиненным "/" по-прежнему отдаёт DashboardView.
export function LandingView() {
  return (
    <AuthSheetProvider>
      <div className="flex flex-1 flex-col">
        <LandingJsonLd />
        <SiteHeader />
        {/* Основное содержимое одним ориентиром <main>: скринридерам и роботам
          проще отделить его от шапки и подвала. */}
        <main className="flex flex-1 flex-col">
          <Hero />
          <FeatureTicker />
          <HowItWorks />
          <Audiences />
          <TeacherSection />
          <PlatformGrid />
          <Faq />
          <FinalCta />
          <FeatureTicker reverse />
        </main>
        <LandingFooter />
      </div>
    </AuthSheetProvider>
  );
}
