import { mount } from 'svelte';
import App from './App.svelte';
import { reportUncaughtErrors } from './lib/crash-banner';
import { initLocale } from './lib/i18n';
import './app.css';
import './ui-next.css';

reportUncaughtErrors();
void initLocale().finally(() => {
  mountEntry();
});

function mountEntry(): void {
  const target = document.getElementById('app');
  if (!target) throw new Error('Missing #app mount point');

  // Admin lives in the hash because the bootstrap redirect to the versioned
  // entry drops the URL path but preserves the fragment.
  if (location.hash === '#admin' || location.hash.startsWith('#admin/')) {
    void import('./AdminApp.svelte').then((mod) => mount(mod.default, { target }));
  } else {
    mount(App, { target });
  }
}
