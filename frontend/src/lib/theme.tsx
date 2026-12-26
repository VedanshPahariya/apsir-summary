import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { SettingsService } from "./api";

/** The four UPCA themes. Each one follows 60-30-10 (base, brand, accent). */
export type ThemeId = "pavilion" | "stadium" | "redball" | "floodlights";

export interface ThemeInfo {
  id: ThemeId;
  name: string;
  description: string;
  dark: boolean;
  /** Swatches in 60-30-10 order, for the picker. */
  swatches: [string, string, string];
}

export const themes: ThemeInfo[] = [
  { id: "pavilion", name: "Pavilion", description: "Chalk white with pitch green and trophy gold", dark: false, swatches: ["#f5f6f1", "#153b2e", "#c8a13a"] },
  { id: "stadium", name: "Stadium", description: "Cool white with UPCA navy and amber", dark: false, swatches: ["#f3f5f9", "#10264a", "#e9a21b"] },
  { id: "redball", name: "Red ball", description: "Warm paper with charcoal and ball red", dark: false, swatches: ["#f9f7f4", "#262a2f", "#b3262d"] },
  { id: "floodlights", name: "Floodlights", description: "Dark theme for night sessions, with floodlight amber", dark: true, swatches: ["#111821", "#1a2430", "#f0b43c"] },
];

const isTheme = (t: string): t is ThemeId => themes.some((x) => x.id === t);

/** normalizeTheme maps any stored value (including the old light, dark and
 *  system values) to a theme id. */
export function normalizeTheme(t: string | null | undefined): ThemeId {
  if (t && isTheme(t)) return t;
  if (t === "dark") return "floodlights";
  if (t === "system" && typeof window !== "undefined" && window.matchMedia?.("(prefers-color-scheme: dark)").matches) return "floodlights";
  return "pavilion";
}

interface ThemeCtx {
  theme: ThemeId;
  info: ThemeInfo;
  setTheme: (t: ThemeId) => void;
}

const Ctx = createContext<ThemeCtx>({ theme: "pavilion", info: themes[0], setTheme: () => {} });

/** ThemeProvider applies the remembered theme (stored in Go global settings). */
export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<ThemeId>("pavilion");
  const info = themes.find((t) => t.id === theme) ?? themes[0];

  useEffect(() => {
    SettingsService.UIPrefs()
      .then((p) => setThemeState(normalizeTheme(p.theme)))
      .catch(() => {});
  }, []);

  useEffect(() => {
    const root = document.documentElement;
    root.dataset.theme = theme;
    root.classList.toggle("dark", info.dark);
    root.style.colorScheme = info.dark ? "dark" : "light";
  }, [theme, info.dark]);

  const setTheme = useCallback((t: ThemeId) => {
    setThemeState(t);
    SettingsService.SetUIPrefs({ theme: t }).catch(() => {});
  }, []);

  return <Ctx.Provider value={{ theme, info, setTheme }}>{children}</Ctx.Provider>;
}

export const useTheme = () => useContext(Ctx);
