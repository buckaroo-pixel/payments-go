"use client";

import { useEffect } from "react";

// Клавиши навигации: только они переводят интерфейс в «режим клавиатуры».
// Enter/пробел/буквы — нет: нажатие Enter на только что кликнутой мышью кнопке
// не должно вдруг рисовать вокруг неё рамку.
const NAV_KEYS = new Set(["Tab", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Home", "End", "PageUp", "PageDown"]);

// Контур фокуса виден, только если человек ходит по странице с клавиатуры:
// <html data-input="keyboard"> ставится по Tab/стрелкам и снимается любым
// нажатием мыши или касанием (стили — в globals.css). Так клик мышью, в том
// числе повторный по тому же элементу, рамки не даёт, а навигация с
// клавиатуры остаётся видимой.
export function InputModality() {
  useEffect(() => {
    const root = document.documentElement;
    const setMode = (mode: "keyboard" | "pointer") => {
      if (root.dataset.input !== mode) root.dataset.input = mode;
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (NAV_KEYS.has(e.key) && !e.ctrlKey && !e.metaKey && !e.altKey) setMode("keyboard");
    };
    const onPointer = () => setMode("pointer");

    root.dataset.input = "pointer";
    window.addEventListener("keydown", onKeyDown, true);
    window.addEventListener("pointerdown", onPointer, true);
    return () => {
      window.removeEventListener("keydown", onKeyDown, true);
      window.removeEventListener("pointerdown", onPointer, true);
    };
  }, []);

  return null;
}
