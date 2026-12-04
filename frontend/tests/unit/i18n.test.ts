import { describe, expect, it, beforeEach } from 'vitest';
import { t, setLocale, getLocale, detectLocale, registerLocale } from '../../src/lib/i18n';

describe('i18n', () => {
  beforeEach(() => {
    setLocale('zh-CN');
  });

  it('returns the zh-CN string by default', () => {
    expect(t('admin.title')).toBe('管理后台');
  });

  it('falls back to en when the active locale lacks the key', () => {
    registerLocale('test-partial', { 'admin.title': 'partial' });
    setLocale('test-partial');
    expect(t('admin.title')).toBe('partial');
    expect(t('admin.status')).toBe('Status');
  });

  it('returns the key itself when no locale has it', () => {
    expect(t('no.such.key.anywhere')).toBe('no.such.key.anywhere');
  });

  it('interpolates params', () => {
    expect(t('admin.version_line', { version: '1.2.3' })).toContain('1.2.3');
  });

  it('switches locale', () => {
    setLocale('en');
    expect(getLocale()).toBe('en');
    expect(t('admin.title')).toBe('Admin');
  });

  it('detects locale from navigator language', () => {
    expect(detectLocale('zh-CN')).toBe('zh-CN');
    expect(detectLocale('zh')).toBe('zh-CN');
    expect(detectLocale('en-US')).toBe('en');
    expect(detectLocale('fr-FR')).toBe('zh-CN');
  });
});
