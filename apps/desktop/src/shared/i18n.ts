// The shell speaks the Nemini web app's languages; the system's language picks one (English
// otherwise), unless the human chose one in the settings (0.1.0-alpha.7: a tester whose system
// isn't in the language they want). The main window follows: it opens the site's own pages for
// that language (/l/<locale>/) — always, because the site remembers the last one it was opened in.
import { STRINGS } from './strings'

export const LANGS = ['en', 'fr', 'de', 'zh', 'es', 'ja'] as const
export type Lang = typeof LANGS[number]
export type T = (key: string, vars?: Record<string, string | number>) => string

/** each language in its own words (the settings' list), and the website's locale for it (its /l/<locale>/ pages) */
export const LANG_NAMES: Record<Lang, string> = { en: 'English', fr: 'Français', de: 'Deutsch', zh: '中文', es: 'Español', ja: '日本語' }
export const SITE_LOCALES: Record<Lang, string> = { en: 'en-US', fr: 'fr-FR', de: 'de-DE', zh: 'zh-CN', es: 'es-ES', ja: 'ja-JP' }

/** a saved choice: one of the app's languages, or undefined (the system's) */
export function savedLang(v: unknown): Lang | undefined {
  return typeof v === 'string' && (LANGS as readonly string[]).includes(v) ? v as Lang : undefined
}

/** "fr-FR", "zh-Hans-CN", "pt-BR" → a language the app has, else English. */
export function pickLang(locale: string | null | undefined): Lang {
  const l = (locale || '').toLowerCase().split(/[-_]/)[0]
  return (LANGS as readonly string[]).includes(l) ? l as Lang : 'en'
}

export function translator(lang: Lang): T {
  const i = Math.max(0, LANGS.indexOf(lang))
  return (key, vars) => {
    const row = STRINGS[key]
    let s = row ? (row[i] || row[0]) : key
    if (vars) s = s.replace(/\{\{\s*(\w+)\s*\}\}/g, (m, k: string) => (k in vars ? String(vars[k]) : m))
    return s
  }
}
