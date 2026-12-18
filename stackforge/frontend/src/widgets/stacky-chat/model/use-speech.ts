"use client";

import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";

// Озвучивание ответа встроенным синтезатором браузера (Web Speech API):
// ничего не уходит на сервер, голос выбирает сам браузер/система. Одновременно
// звучит один ответ; повторный клик по нему останавливает.
const subscribeNever = () => () => {};
const supportedOnClient = () => "speechSynthesis" in window;
const supportedOnServer = () => false;

export function useSpeech() {
  // useSyncExternalStore, а не проверка в рендере: на сервере и при гидратации
  // кнопки нет, появляется уже в браузере — без расхождения разметки.
  const supported = useSyncExternalStore(subscribeNever, supportedOnClient, supportedOnServer);
  const [speakingKey, setSpeakingKey] = useState<string | null>(null);
  const activeRef = useRef<SpeechSynthesisUtterance | null>(null);

  const stop = useCallback(() => {
    if (!("speechSynthesis" in window)) return;
    activeRef.current = null;
    window.speechSynthesis.cancel();
    setSpeakingKey(null);
  }, []);

  const toggle = useCallback(
    (key: string, text: string) => {
      if (!("speechSynthesis" in window) || !text) return;
      if (activeRef.current && speakingKey === key) {
        stop();
        return;
      }
      window.speechSynthesis.cancel();
      const utterance = new SpeechSynthesisUtterance(text);
      utterance.lang = "ru-RU";
      const finish = () => {
        // событие отменённой реплики не должно сбросить уже новую
        if (activeRef.current === utterance) {
          activeRef.current = null;
          setSpeakingKey(null);
        }
      };
      utterance.onend = finish;
      utterance.onerror = finish;
      activeRef.current = utterance;
      setSpeakingKey(key);
      window.speechSynthesis.speak(utterance);
    },
    [speakingKey, stop],
  );

  // Ушли со страницы — не продолжаем говорить.
  useEffect(() => {
    return () => {
      if ("speechSynthesis" in window) window.speechSynthesis.cancel();
    };
  }, []);

  return { supported, speakingKey, toggle, stop };
}
