import { useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Combobox } from "@/components/common/combobox";
import { toAppError } from "@/lib/apperror";
import { useAuth } from "@/lib/auth";
import { addDistrict } from "@/lib/districts";
import type { Option } from "@/lib/refdata";

interface Props {
  options: Option[];
  value: string;
  onChange: (v: string | null) => void;
  invalid?: boolean;
}

/**
 * DistrictSelect chooses a player's district. A Super Admin can also type one
 * that is not listed and add it; the server lets nobody else change the shared
 * list, so other users are told who can.
 */
export function DistrictSelect({ options, value, onChange, invalid }: Props) {
  const { session } = useAuth();
  const qc = useQueryClient();
  const [adding, setAdding] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  async function add(name: string) {
    setAdding(name);
    setError(null);
    onChange(null); // never save the player under the previous district meanwhile
    try {
      const id = await addDistrict(name);
      await qc.refetchQueries({ queryKey: ["reference"] });
      toast.success(`District “${name}” added`);
      if (mounted.current) onChange(id);
    } catch (e) {
      if (!mounted.current) return;
      setError(toAppError(e).message);
      onChange(value || null);
    } finally {
      if (mounted.current) setAdding(null);
    }
  }

  return (
    <>
      <Combobox
        options={options}
        value={value}
        onChange={(v) => {
          setError(null);
          onChange(v);
        }}
        placeholder={adding ? `Adding “${adding}”…` : "Choose district"}
        invalid={invalid}
        disabled={!!adding}
        onAdd={session?.super_admin ? (name) => void add(name) : undefined}
        emptyText={session?.super_admin ? undefined : "No match. Ask the Super Admin to add a district."}
      />
      {error && (
        <p role="alert" className="mt-1 text-xs text-destructive">
          {error}
        </p>
      )}
    </>
  );
}
