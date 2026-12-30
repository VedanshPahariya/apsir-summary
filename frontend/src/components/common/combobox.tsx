import { useEffect, useRef, useState } from "react";
import { defaultFilter } from "cmdk";
import { Check, ChevronsUpDown, Loader2, Plus, X } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { toAppError } from "@/lib/apperror";
import { displayName, normalizeExactName, type Option } from "@/lib/refdata";
import { uuidv7 } from "@/lib/uuid";
import { cn } from "@/lib/utils";

export interface ComboboxProps {
  options: Option[];
  value: string | null | undefined;
  onChange: (v: string | null) => void;
  placeholder: string;
  allLabel?: string; // when set, shows a clear entry (filters)
  className?: string;
  disabled?: boolean;
  invalid?: boolean;
  id?: string;
}

const ADD = "__add__";

/** Ranks options containing the typed text, best first, with the Add entry
 *  always last: Enter takes a listed option before it adds a new one. */
function addableFilter(value: string, search: string): number {
  if (value === ADD) return 0.001;
  const label = normalizeExactName(value.slice(0, value.lastIndexOf(" ")));
  const at = label.indexOf(normalizeExactName(search));
  return at < 0 ? 0 : at === 0 ? 1 : 0.5;
}

/**
 * Combobox is a searchable select for long lists (teams, players, venues).
 * With onAdd it also offers "Add “…”" for a typed name not in the list. That
 * is always an explicit choice; closing the list never adds anything
 * (CreatableCombobox does).
 */
export function Combobox({
  options, value, onChange, placeholder, allLabel, className, disabled, invalid, id, onAdd, emptyText = "No match.",
}: ComboboxProps & { onAdd?: (name: string) => void; emptyText?: string }) {
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const selected = options.find((o) => o.value === value);
  const typed = displayName(text);
  const canAdd = !!onAdd && typed !== "" && !options.some((o) => normalizeExactName(o.label) === normalizeExactName(typed));
  const toggle = (o: boolean) => {
    setOpen(o);
    if (!o) setText("");
  };
  return (
    <Popover open={open} onOpenChange={toggle}>
      <PopoverTrigger asChild>
        <Button
          id={id}
          variant="outline"
          role="combobox"
          aria-expanded={open}
          aria-invalid={invalid || undefined}
          disabled={disabled}
          className={cn("h-9 w-full justify-between gap-2 font-normal", !selected && "text-muted-foreground", invalid && "border-destructive", className)}
        >
          <span className="truncate">{selected ? selected.label : placeholder}</span>
          {selected && allLabel ? (
            <X
              className="size-3.5 opacity-60 hover:opacity-100"
              onPointerDown={(e) => {
                e.preventDefault();
                e.stopPropagation();
                onChange(null);
              }}
            />
          ) : (
            <ChevronsUpDown className="size-3.5 opacity-50" />
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[--radix-popover-trigger-width] max-w-[calc(100vw-2rem)] min-w-56 p-0" align="start">
        <Command filter={onAdd ? addableFilter : defaultFilter}>
          <CommandInput placeholder={onAdd ? "Type to search or add…" : "Search…"} value={text} onValueChange={setText} />
          <CommandList>
            <CommandEmpty>{emptyText}</CommandEmpty>
            <CommandGroup>
              {allLabel && (
                <CommandItem
                  value={"__all " + allLabel}
                  onSelect={() => {
                    onChange(null);
                    toggle(false);
                  }}
                >
                  <Check className={cn("size-4", value ? "opacity-0" : "opacity-100")} />
                  {allLabel}
                </CommandItem>
              )}
              {options.map((o) => (
                <CommandItem
                  key={o.value}
                  value={o.label + " " + (o.hint ?? "") + " " + o.value}
                  onSelect={() => {
                    onChange(o.value);
                    toggle(false);
                  }}
                >
                  <Check className={cn("size-4", value === o.value ? "opacity-100" : "opacity-0")} />
                  <span className="truncate">{o.label}</span>
                  {o.hint && <span className="ml-auto text-xs text-muted-foreground">{o.hint}</span>}
                </CommandItem>
              ))}
              {canAdd && (
                <CommandItem
                  value={ADD}
                  onSelect={() => {
                    toggle(false);
                    onAdd(typed);
                  }}
                >
                  <Plus className="size-4" />
                  <span className="truncate">Add “{typed}”</span>
                </CommandItem>
              )}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

export interface CreatableComboboxProps extends ComboboxProps {
  /** Called with the debounced (250 ms) typed text while it differs from the
   *  selection, so the parent can run a Db search past the preload cap. */
  onSearch?: (q: string) => void;
  /** Creates (or Go-side reuses) a record for the typed name and returns its
   *  id. Return null to keep the text pending without creating (e.g. a new
   *  tournament whose category is not chosen yet). intentId is stable per
   *  typed name, so retries never duplicate. */
  onCreate?: (name: string, intentId: string) => Promise<{ id: string; created: boolean } | null>;
  /** False while the parent needs more input before creation is valid; the
   *  typed text stays pending instead of being created or discarded. */
  canCreate?: boolean;
  /** Reports the pending (unresolved) typed name, or null when resolved. */
  onPendingText?: (text: string | null) => void;
  /** Called when Enter/create is attempted while canCreate is false: the
   *  parent typically moves focus to the next required field instead of
   *  creating. The popover is closed before this runs. */
  onEnterWhilePending?: () => void;
  createLabel?: string;
}

/**
 * CreatableCombobox is a searchable select that also creates: typing filters
 * the list as you type, and a typed name with no exact match is inserted on
 * Enter or when the popover closes (blur), via onCreate. An exact normalized
 * match (trimmed, collapsed spaces, case-insensitive) reuses the existing
 * record instead of creating a duplicate. Esc reverts the text. Typed text
 * is preserved on any error.
 */
export function CreatableCombobox(props: CreatableComboboxProps) {
  const { options, value, onChange, placeholder, allLabel, className, disabled, invalid, id, onSearch, onCreate, canCreate = true, onPendingText, onEnterWhilePending, createLabel } = props;
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [creating, setCreating] = useState(false);
  const [createErr, setCreateErr] = useState<string | null>(null);
  const creatingRef = useRef(false);
  const intentRef = useRef<{ key: string; id: string } | null>(null);
  const skipCreateOnCloseRef = useRef(false);
  const prevValueRef = useRef(value);

  const selected = options.find((o) => o.value === value);
  const dirty = displayName(text) !== "" && normalizeExactName(text) !== normalizeExactName(selected?.label ?? "");
  const pending = dirty ? displayName(text) : null;
  const exactOption = text.trim() ? options.find((o) => normalizeExactName(o.label) === normalizeExactName(text)) : undefined;

  const dirtyRef = useRef(dirty);
  dirtyRef.current = dirty;

  // Adopt the label when the value changes from outside (not while typing).
  useEffect(() => {
    if (prevValueRef.current !== value) {
      prevValueRef.current = value;
      const sel = options.find((o) => o.value === value);
      if (sel) setText(sel.label);
    }
  }, [value, options]);

  // Debounced Db search while typing an unresolved name.
  useEffect(() => {
    if (!dirty || !onSearch) return;
    const t = setTimeout(() => onSearch(displayName(text)), 250);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [text]);

  // Report pending text to the parent (e.g. tournament category fields).
  useEffect(() => {
    onPendingText?.(pending);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pending]);

  function clearIntent() {
    intentRef.current = null;
  }

  function selectOption(o: Option) {
    skipCreateOnCloseRef.current = true;
    clearIntent();
    setCreateErr(null);
    setText(o.label);
    onChange(o.value);
    setOpen(false);
  }

  function clearSelection() {
    skipCreateOnCloseRef.current = true;
    clearIntent();
    setCreateErr(null);
    setText("");
    onChange(null);
    setOpen(false);
  }

  async function attemptCreate() {
    if (creatingRef.current) return;
    const name = displayName(text);
    if (!name) return;
    if (exactOption) {
      selectOption(exactOption);
      return;
    }
    if (!onCreate) return;
    if (!canCreate) {
      onEnterWhilePending?.(); // stays pending; parent advances focus to the missing input
      return;
    }
    const key = normalizeExactName(name);
    if (intentRef.current?.key !== key) intentRef.current = { key, id: uuidv7() };
    creatingRef.current = true;
    setCreating(true);
    setCreateErr(null);
    try {
      const r = await onCreate(name, intentRef.current.id);
      if (r) {
        skipCreateOnCloseRef.current = true;
        clearIntent();
        setText(name);
        onChange(r.id);
        setOpen(false);
        if (r.created) toast.success(`Created “${name}”`);
      }
    } catch (e) {
      setCreateErr(toAppError(e).message);
    } finally {
      creatingRef.current = false;
      setCreating(false);
    }
  }

  function handleOpenChange(next: boolean) {
    if (!next) {
      // Closing the popover is the blur commit point, unless the close came
      // from selecting/clearing/Esc (skipCreateOnCloseRef).
      if (!skipCreateOnCloseRef.current && dirtyRef.current) void attemptCreate();
      skipCreateOnCloseRef.current = false;
    }
    setOpen(next);
  }

  const triggerText = selected && !dirty ? selected.label : text.trim() ? displayName(text) : placeholder;

  return (
    <>
      <Popover open={open} onOpenChange={handleOpenChange}>
        <PopoverTrigger asChild>
          <Button
            id={id}
            variant="outline"
            role="combobox"
            aria-expanded={open}
            aria-invalid={invalid || undefined}
            disabled={disabled}
            className={cn("h-9 w-full justify-between gap-2 font-normal", !selected && !dirty && "text-muted-foreground", invalid && "border-destructive", className)}
          >
            <span className="truncate">{triggerText}</span>
            {creating ? (
              <Loader2 className="size-3.5 shrink-0 animate-spin opacity-60" />
            ) : selected && allLabel ? (
              <X
                className="size-3.5 opacity-60 hover:opacity-100"
                onPointerDown={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  clearSelection();
                }}
              />
            ) : (
              <ChevronsUpDown className="size-3.5 opacity-50" />
            )}
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-[--radix-popover-trigger-width] max-w-[calc(100vw-2rem)] min-w-56 p-0" align="start">
          <Command>
            <CommandInput
              placeholder="Type to search or add…"
              value={text}
              onValueChange={(v) => {
                setText(v);
                setCreateErr(null);
              }}
              disabled={creating}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  if (exactOption) {
                    e.preventDefault();
                    selectOption(exactOption);
                  } else if (dirty && !canCreate && onEnterWhilePending) {
                    // Advance to the next required input (e.g. tournament
                    // category) instead of creating or submitting the form.
                    e.preventDefault();
                    skipCreateOnCloseRef.current = true;
                    setOpen(false);
                    onEnterWhilePending();
                  } else if (dirty) {
                    e.preventDefault();
                    void attemptCreate();
                  }
                } else if (e.key === "Escape") {
                  skipCreateOnCloseRef.current = true;
                  clearIntent();
                  setCreateErr(null);
                  setText(selected?.label ?? "");
                }
              }}
            />
            <CommandList>
              <CommandEmpty>{dirty ? `No match for “${displayName(text)}” — press Enter to create it.` : "No match."}</CommandEmpty>
              <CommandGroup>
                {allLabel && (
                  <CommandItem value={"__all " + allLabel} onSelect={clearSelection}>
                    <Check className={cn("size-4", value ? "opacity-0" : "opacity-100")} />
                    {allLabel}
                  </CommandItem>
                )}
                {dirty && !exactOption && onCreate && (
                  <CommandItem value={`__create_new__ ${text}`} onSelect={() => void attemptCreate()}>
                    <Plus className="mr-2 size-4 shrink-0" />
                    <span className="truncate">
                      {createLabel ?? "Create"} “{displayName(text)}”
                    </span>
                  </CommandItem>
                )}
                {options.map((o) => (
                  <CommandItem
                    key={o.value}
                    value={o.label + " " + (o.hint ?? "") + " " + o.value}
                    onSelect={() => selectOption(o)}
                  >
                    <Check className={cn("size-4", value === o.value ? "opacity-100" : "opacity-0")} />
                    <span className="truncate">{o.label}</span>
                    {o.hint && <span className="ml-auto text-xs text-muted-foreground">{o.hint}</span>}
                  </CommandItem>
                ))}
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
      {createErr && (
        <p role="alert" className="mt-1 text-xs text-destructive">
          {createErr}
        </p>
      )}
    </>
  );
}
