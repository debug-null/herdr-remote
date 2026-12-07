import { t } from './i18n';
export function terminalTextError(text: string): string {
  if (!text) return t('input.enter_text');
  if (new TextEncoder().encode(text).length > 65_536) return t('input.too_large');
  if (/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/u.test(text)
    || Array.from(text).some(value => value.codePointAt(0)! >= 0xd800 && value.codePointAt(0)! <= 0xdfff)) {
    return t('terminal.one_line_hint');
  }
  return '';
}
