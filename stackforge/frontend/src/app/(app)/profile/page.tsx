import { SettingsView, parseSettingsSection } from "@/views/profile";

export default async function Page({ searchParams }: PageProps<"/profile">) {
  const { section } = await searchParams;
  return <SettingsView section={parseSettingsSection(section)} />;
}
