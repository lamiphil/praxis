import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';

export type Language = 'fr' | 'en';

const STORAGE_KEY = 'praxis-language';

function initialLanguage(): Language {
  let language: Language;
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    language = saved === 'fr' || saved === 'en' ? saved : navigator.language.toLowerCase().startsWith('fr') ? 'fr' : 'en';
  } catch { language = navigator.language.toLowerCase().startsWith('fr') ? 'fr' : 'en'; }
  document.documentElement.lang = language;
  return language;
}

const LanguageContext = createContext<{ language: Language; setLanguage: (language: Language) => void } | null>(null);

export function LanguageProvider({ children }: { children: ReactNode }) {
  const [language, setLanguage] = useState(initialLanguage);
  useEffect(() => {
    document.documentElement.lang = language;
    try { localStorage.setItem(STORAGE_KEY, language); } catch { /* storage is unavailable */ }
  }, [language]);
  return <LanguageContext value={{ language, setLanguage }}>{children}</LanguageContext>;
}

export function useLanguage() {
  const value = useContext(LanguageContext);
  if (!value) throw new Error('LanguageProvider is missing');
  return value;
}

export const text = (language: Language, french: string, english: string) => language === 'fr' ? french : english;
