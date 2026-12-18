import { redirect } from "next/navigation";
import { requireSession, hasRole } from "@/shared/session";

// Контент курсов/задач создаём и правим мы сами — teacher
// этого не делает, только ведёт свой класс. Бэкенд уже это проверяет
// (canManageContent = admin-only в router.go), здесь — чтобы не пускать
// не-админа даже до формы, а не только до её сабмита.
export default async function AdminLayout({ children }: LayoutProps<"/admin">) {
  const session = await requireSession();
  if (!hasRole(session, "admin")) {
    redirect("/");
  }
  return children;
}
