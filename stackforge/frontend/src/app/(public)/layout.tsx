import { SiteHeader } from "@/widgets/site-header";
import { AuthSheetProvider } from "@/widgets/auth-sheet";

// Публичные страницы без входа (витрина курсов): та же шапка сайта, что у
// лендинга и входа, без каркаса приложения.
export default function PublicGroupLayout({ children }: { children: React.ReactNode }) {
  return (
    <AuthSheetProvider>
      <div className="flex min-h-full flex-1 flex-col">
        <SiteHeader />
        <main className="flex flex-1 flex-col">{children}</main>
      </div>
    </AuthSheetProvider>
  );
}
