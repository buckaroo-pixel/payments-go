"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Plus } from "lucide-react";
import { createGroup } from "../api/manage-group";
import { UserPicker } from "./UserPicker";
import type { UserSearchItem } from "@/entities/user";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/shared/ui/dialog";

// CourseOption — курс, на который можно завести поток: архивные отсеивает
// сервер (новый поток на архивном курсе core-api не заведёт), черновик
// помечен — admin видит и их.
export interface CourseOption {
  id: number;
  title: string;
  draft: boolean;
}

// Новый поток — только admin: название, вуз, семестр, курс и
// преподаватель-владелец. Студентов добавляют уже на экране потока.
export function CreateGroupDialog({ courses }: { courses: CourseOption[] }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [institution, setInstitution] = useState("");
  const [term, setTerm] = useState("");
  const [courseId, setCourseId] = useState("");
  const [owner, setOwner] = useState<UserSearchItem | null>(null);
  const [pending, startTransition] = useTransition();

  const ready = name.trim() !== "" && institution.trim() !== "" && term.trim() !== "" && courseId !== "" && owner !== null;

  function submit() {
    if (!owner) return;
    startTransition(async () => {
      const res = await createGroup({ name, institution, term, courseId: Number(courseId), ownerId: owner.id });
      if (res.error) {
        toast.error(res.error);
        return;
      }
      toast.success(`Поток «${name.trim()}» создан`);
      setOpen(false);
      if (res.id) router.push(`/groups/${res.id}`);
    });
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button className="h-9 shrink-0 gap-1.5 text-[13px]">
          <Plus className="size-4" />
          Новый поток
        </Button>
      </DialogTrigger>
      <DialogContent className="max-h-[90vh] overflow-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="font-mono text-[16px] font-bold">Новый поток</DialogTitle>
          <DialogDescription>Учебная группа вуза на одном курсе. Студентов добавите на экране потока.</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-3">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="group-name" className="font-mono text-[12px]">
                Название
              </Label>
              <Input id="group-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="ИУ7-31Б" disabled={pending} />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="group-term" className="font-mono text-[12px]">
                Семестр
              </Label>
              <Input id="group-term" value={term} onChange={(e) => setTerm(e.target.value)} placeholder="осень 2026" disabled={pending} />
            </div>
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="group-institution" className="font-mono text-[12px]">
              Вуз
            </Label>
            <Input
              id="group-institution"
              value={institution}
              onChange={(e) => setInstitution(e.target.value)}
              placeholder="МГТУ им. Баумана"
              disabled={pending}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="group-course" className="font-mono text-[12px]">
              Курс
            </Label>
            {courses.length === 0 ? (
              <p className="text-[13px] text-muted-foreground">Нет курсов, на которые можно завести поток: все в архиве или ещё не созданы.</p>
            ) : (
              <Select value={courseId} onValueChange={setCourseId} disabled={pending}>
                <SelectTrigger id="group-course" className="w-full">
                  <SelectValue placeholder="Выберите курс" />
                </SelectTrigger>
                <SelectContent>
                  {courses.map((c) => (
                    <SelectItem key={c.id} value={String(c.id)}>
                      {c.title}
                      {c.draft && <span className="font-mono text-[11px] text-muted-foreground"> · черновик</span>}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          </div>
          <UserPicker id="group-owner" label="Преподаватель" role="teacher" value={owner} onChange={setOwner} disabled={pending} />
          <DialogFooter>
            <Button type="button" onClick={submit} disabled={pending || !ready} className="h-10">
              {pending ? "Создаём…" : "Создать поток"}
            </Button>
          </DialogFooter>
        </div>
      </DialogContent>
    </Dialog>
  );
}
