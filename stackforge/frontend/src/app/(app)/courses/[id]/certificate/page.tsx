import { CertificateView } from "@/views/certificate";

export default async function Page({ params }: PageProps<"/courses/[id]/certificate">) {
  const { id } = await params;
  return <CertificateView courseId={id} />;
}
