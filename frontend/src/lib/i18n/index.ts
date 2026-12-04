import { writable, get, derived } from 'svelte/store';
import zhCN from './zh-CN';
import en from './en';

export type Dictionary = Record<string, string>;

const dictionaries: Record<string, Dictionary> = {
  'zh-CN': zhCN,
  en,
};

export const DEFAULT_LOCALE = 'zh-CN';

export function registerLocale(name: string, dict: Dictionary): void {
  dictionaries[name] = { ...(dictionaries[name] ?? {}), ...dict };
}

const localeStore = writable<string>(DEFAULT_LOCALE);

export function getLocale(): string {
  return get(localeStore);
}

export function setLocale(name: string): void {
  localeStore.set(name in dictionaries ? name : DEFAULT_LOCALE);
}

export const locale = derived(localeStore, (v) => v);

export function detectLocale(navigatorLanguage: string | undefined): string {
  const lang = (navigatorLanguage ?? '').toLowerCase();
  if (lang.startsWith('zh')) return 'zh-CN';
  if (lang.startsWith('en')) return 'en';
  return DEFAULT_LOCALE;
}

export function initLocale(storageKey = 'herdr.locale', nav?: string): void {
  let stored: string | null;
  try {
    stored = globalThis.localStorage?.getItem(storageKey) ?? null;
  } catch {
    stored = null;
  }
  setLocale(stored ?? detectLocale(nav ?? globalThis.navigator?.language));
}

function lookup(name: string, key: string): string | undefined {
  return dictionaries[name]?.[key];
}

export function translate(localeName: string, key: string, params?: Record<string, string | number>): string {
  const raw = lookup(localeName, key) ?? lookup('en', key) ?? lookup(DEFAULT_LOCALE, key) ?? key;
  if (!params) return raw;
  return raw.replace(/\{(\w+)\}/g, (match, name: string) =>
    name in params ? String(params[name]) : match,
  );
}

export function t(key: string, params?: Record<string, string | number>): string {
  return translate(getLocale(), key, params);
}

export const i18n = derived(localeStore, () => (key: string, params?: Record<string, string | number>) =>
  t(key, params),
);
