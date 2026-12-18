import Link from "next/link";
import { Plus } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/shared/ui/tooltip";

// «Новый чат» — иконка-плюс, ведёт на страницу создания чата (/stacky:
// приветствие и поле ввода) — сам чат создаётся первым сообщением, пустых
// чатов не остаётся.
export function NewThreadLink({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button asChild variant="ghost" size="icon" className="size-8 text-muted-foreground hover:text-foreground">
          <Link href="/stacky" onClick={onNavigate} aria-label="Новый чат">
            <Plus className="size-5" />
          </Link>
        </Button>
      </TooltipTrigger>
      <TooltipContent>Новый чат</TooltipContent>
    </Tooltip>
  );
}
