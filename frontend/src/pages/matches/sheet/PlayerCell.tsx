import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { UserPlus, UserRoundPen } from "lucide-react";
import { Popover, PopoverAnchor, PopoverContent } from "@/components/ui/popover";
import { PlayerService, TeamService } from "@/lib/api";
import { useApi } from "@/lib/query";
import { displayName, normalizeExactName, useDebouncedValue } from "@/lib/refdata";
import { cn } from "@/lib/utils";
import { gridKeys } from "../grid";
import type { PickedPlayer } from "./draft";
import { useNewPlayer } from "./NewPlayer";
import { useTeamCheck } from "./TeamCheck";

interface Choice {
  kind: "player" | "new" | "sub";
  id: string;
  name: string;
  hint?: string;
}

export interface PlayerCellProps {
  teamId: string;
  teamName?: string;
  value: PickedPlayer | null;
  onChange: (p: PickedPlayer | null) => void;
  /** Unsaved players already named on the sheet for this team, offered first. */
  sheetPlayers?: PickedPlayer[];
  /** Fielder cells: a typed name can be used as a substitute fielder. */
  substitute?: { name: string; onChange: (name: string) => void };
  placeholder?: string;
  invalid?: boolean;
  title?: string;
  disabled?: boolean;
  className?: string;
  /** Ruled-line style (captain, keeper) instead of a grid cell. */
  line?: boolean;
  r?: number;
  c?: string;
  "aria-label"?: string;
}

/**
 * PlayerCell is a type-ahead player field for the scoresheet. It offers the
 * team's roster and players already on the sheet first, then any other
 * player, and finally "Add … as a new player", which opens the new-player
 * pop-up. Enter picks, Escape restores, arrows move the highlight. A player
 * of the opposing team is questioned before the pick is accepted.
 */
export function PlayerCell({ teamId, teamName, value, onChange, sheetPlayers = [], substitute, placeholder, invalid, title, disabled, className, line, r, c, ...rest }: PlayerCellProps) {
  const shown = value?.name ?? substitute?.name ?? "";
  const [text, setText] = useState(shown);
  const [open, setOpen] = useState(false);
  const [hi, setHi] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const newPlayer = useNewPlayer();
  const teamCheck = useTeamCheck();
  useEffect(() => {
    if (!open) setText(shown);
  }, [shown, open]);

  const q = useDebouncedValue(text, 200);
  const typing = open && normalizeExactName(text) !== normalizeExactName(shown);
  const roster = useApi(["roster", teamId], () => TeamService.Roster(teamId), { enabled: !!teamId && open, staleTime: 30_000 });
  const search = useApi(["sheet-player-search", q], () => PlayerService.List({ q, filters: {}, sort: "name", cursor: "", limit: 12 }), {
    enabled: open && typing && q.trim().length >= 2,
  });

  const choices = useMemo<Choice[]>(() => {
    const needle = typing ? normalizeExactName(text) : "";
    const match = (n: string) => !needle || normalizeExactName(n).includes(needle);
    const seen = new Set<string>();
    const out: Choice[] = [];
    const push = (ch: Choice) => {
      if (seen.has(ch.id)) return;
      seen.add(ch.id);
      out.push(ch);
    };
    for (const p of sheetPlayers) if (match(p.name)) push({ kind: "player", id: p.id, name: p.name, hint: "On this sheet" });
    for (const r of roster.data ?? []) if (match(r.player.name)) push({ kind: "player", id: r.player.id, name: r.player.name, hint: teamName });
    if (typing) {
      for (const p of search.data?.items ?? []) {
        push({ kind: "player", id: p.id, name: p.display_name || p.name, hint: [p.district?.name, p.player_type?.name].filter(Boolean).join(", ") || "Other team" });
      }
    }
    const typed = displayName(text);
    if (typing && typed) {
      if (substitute) out.push({ kind: "sub", id: "__sub", name: typed });
      if (teamId) out.push({ kind: "new", id: "__new", name: typed });
    }
    return out.slice(0, 40);
  }, [sheetPlayers, roster.data, search.data, text, typing, teamName, substitute, teamId]);

  useEffect(() => setHi(0), [text]);

  async function pick(ch: Choice | undefined) {
    if (!ch) return;
    setOpen(false);
    if (ch.kind === "player") {
      const player = { id: ch.id, name: ch.name };
      const answer = player.id === value?.id ? "ok" : await teamCheck(teamId, player, !!substitute);
      if (answer === "ok") {
        substitute?.onChange("");
        onChange(player);
      } else if (answer === "substitute") {
        onChange(null);
        substitute?.onChange(ch.name);
      } else {
        setText(shown);
      }
      return;
    }
    if (ch.kind === "sub") {
      onChange(null);
      substitute?.onChange(ch.name);
      return;
    }
    const created = await newPlayer(teamId, ch.name);
    if (created) {
      substitute?.onChange("");
      onChange(created);
      setText(created.name); // focus reopens the list before the new value arrives
    } else {
      setText(shown);
    }
    inputRef.current?.focus();
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === "ArrowDown" && open) {
      e.preventDefault();
      setHi((h) => Math.min(h + 1, choices.length - 1));
    } else if (e.key === "ArrowUp" && open) {
      e.preventDefault();
      setHi((h) => Math.max(h - 1, 0));
    } else if (e.key === "Enter") {
      if (open && typing) {
        e.preventDefault();
        void pick(choices[hi]);
      } else {
        setOpen(false);
        gridKeys(e);
      }
    } else if (e.key === "Escape") {
      setText(shown);
      setOpen(false);
    } else if ((e.key === "Backspace" || e.key === "Delete") && e.currentTarget.selectionStart === 0 && e.currentTarget.selectionEnd === text.length && text) {
      // Clearing the whole cell clears the player.
      e.preventDefault();
      setText("");
      onChange(null);
      substitute?.onChange("");
    }
  }

  return (
    <Popover open={open && !disabled && (choices.length > 0 || typing)} onOpenChange={(o) => !o && setOpen(false)}>
      <PopoverAnchor asChild>
        <input
          ref={inputRef}
          {...rest}
          data-r={r}
          data-c={c}
          value={text}
          disabled={disabled}
          placeholder={placeholder}
          title={title ?? (substitute?.name && !value ? `${substitute.name} (substitute)` : undefined)}
          aria-invalid={invalid || undefined}
          autoComplete="off"
          spellCheck={false}
          onFocus={(e) => {
            setOpen(true);
            e.currentTarget.select();
          }}
          onBlur={() => {
            // Leaving without picking restores the chosen player.
            setTimeout(() => {
              setOpen(false);
              setText(shown);
            }, 120);
          }}
          onChange={(e) => {
            setText(e.target.value);
            setOpen(true);
          }}
          onKeyDown={onKeyDown}
          className={cn(
            line ? "sheet-line" : "sheet-cell",
            "w-full min-w-0 truncate disabled:cursor-default",
            substitute?.name && !value && "italic",
            invalid && !line && "sheet-cell-invalid",
            className,
          )}
        />
      </PopoverAnchor>
      <PopoverContent
        align="start"
        sideOffset={2}
        className="w-72 p-1"
        onOpenAutoFocus={(e) => e.preventDefault()}
        onCloseAutoFocus={(e) => e.preventDefault()}
        // Leaving the input closes the list (onBlur). Reacting to outside events
        // as well closed it when the previous cell's list went away.
        onInteractOutside={(e) => e.preventDefault()}
      >
        {!teamId && <p className="px-2 py-1.5 text-sm text-muted-foreground">Choose both teams in the match details first.</p>}
        {teamId && choices.length === 0 && <p className="px-2 py-1.5 text-sm text-muted-foreground">Type a name to find or add a player.</p>}
        <ul role="listbox" className="max-h-72 overflow-y-auto">
          {choices.map((ch, i) => (
            <li key={ch.kind + ch.id}>
              <button
                type="button"
                role="option"
                aria-selected={i === hi}
                onMouseDown={(e) => e.preventDefault()}
                onMouseMove={() => hi !== i && setHi(i)}
                onClick={() => void pick(ch)}
                className={cn(
                  "flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm",
                  i === hi && "bg-accent text-accent-foreground",
                  ch.kind !== "player" && "border-t first:border-t-0",
                )}
              >
                {ch.kind === "new" && <UserPlus className="size-4 shrink-0 text-ring" />}
                {ch.kind === "sub" && <UserRoundPen className="size-4 shrink-0 text-muted-foreground" />}
                <span className="min-w-0 flex-1 truncate">
                  {ch.kind === "new" ? (
                    <>Add “{ch.name}” as a new player</>
                  ) : ch.kind === "sub" ? (
                    <>Use “{ch.name}” as a substitute fielder</>
                  ) : (
                    ch.name
                  )}
                </span>
                {ch.kind === "player" && ch.hint && <span className="shrink-0 truncate text-xs text-muted-foreground">{ch.hint}</span>}
              </button>
            </li>
          ))}
        </ul>
      </PopoverContent>
    </Popover>
  );
}
