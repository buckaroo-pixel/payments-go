"use client";

import { Plus } from "lucide-react";
import { CreateStandaloneTaskForm } from "./CreateStandaloneTaskForm";
import { Button } from "@/shared/ui/button";
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "@/shared/ui/sheet";

// CreateMissionButton — единственный ember "Каталога задач"; форма в шторке,
// как у "Новый курс" (features/manage-course): создание — редкое действие.
// После создания форма уводит на страницу задачи — там тест-кейсы, тир и теги.
export function CreateMissionButton() {
  return (
    <Sheet>
      <SheetTrigger asChild>
        <Button className="h-9 shrink-0 gap-1.5 text-[13px]">
          <Plus className="size-4" />
          Новая задача
        </Button>
      </SheetTrigger>
      <SheetContent className="overflow-y-auto">
        <SheetHeader>
          <SheetTitle>Новая задача каталога</SheetTitle>
        </SheetHeader>
        <CreateStandaloneTaskForm />
      </SheetContent>
    </Sheet>
  );
}
