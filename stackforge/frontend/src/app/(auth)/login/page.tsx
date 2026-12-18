import { LoginView } from "@/views/login";

export default async function Page({ searchParams }: PageProps<"/login">) {
  const { callbackUrl, expired } = await searchParams;
  return (
    <LoginView
      callbackUrl={typeof callbackUrl === "string" ? callbackUrl : undefined}
      expired={expired === "1"}
    />
  );
}
