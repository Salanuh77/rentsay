"use client";

import { createContext } from "react";

export const MapsBrowserKey = createContext("");

export function MapsProvider({
  browserKey,
  children,
}: {
  browserKey: string;
  children: React.ReactNode;
}) {
  return (
    <MapsBrowserKey.Provider value={browserKey}>
      {children}
    </MapsBrowserKey.Provider>
  );
}
