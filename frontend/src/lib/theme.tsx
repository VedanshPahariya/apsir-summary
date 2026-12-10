import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { SettingsService } from "./api";

export type Theme = "light" | "dark" | "system";

interface ThemeCtx {
  theme: Theme;
  resolved: "light" | "dark";
  setTheme: (t: Theme) => void;
}

const Ctx = createContext<ThemeCtx>({ theme: "light", resolved: "light", setTheme: () => {} });

function resolve(t: Theme): "light" | "dark" {
  if (t === "system") return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  return t;
}

/** ThemeProvider applies the remembered theme (stored in Go global settings). */
export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>("light");
  const resolved = resolve(theme);

  useEffect(() => {
    SettingsService.UIPrefs()
      .then((p) => setThemeState((p.theme as Theme) || "light"))
      .catch(() => {});
  }, []);

  useEffect(() => {
    document.documentElement.classList.toggle("dark", resolved === "dark");
    document.documentElement.style.colorScheme = resolved;
  }, [resolved]);

  const setTheme = useCallback((t: Theme) => {
    setThemeState(t);
    SettingsService.SetUIPrefs({ theme: t }).catch(() => {});
  }, []);

  return <Ctx.Provider value={{ theme, resolved, setTheme }}>{children}</Ctx.Provider>;
}

export const useTheme = () => useContext(Ctx);
