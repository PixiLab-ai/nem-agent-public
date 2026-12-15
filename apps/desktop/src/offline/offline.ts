// The page the main window shows when the Nemini site couldn't be loaded (offline, a name that
// doesn't resolve, a connection refused): what failed, and Retry. The app also tries again by
// itself (main/mainWindow.ts asks the site every few seconds and opens it when it answers).
// A plain bundled page with no preload: Retry is a link into the app (nemini-app://retry), the
// same way the site's own pages reach the app's settings.
import { pickLang, translator } from '../shared/i18n'

const params = new URLSearchParams(location.search)
const lang = pickLang(params.get('lang'))
const t = translator(lang)
document.documentElement.lang = lang
for (const el of document.querySelectorAll<HTMLElement>('[data-t]')) el.textContent = t(el.dataset.t || '')

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T
$<HTMLParagraphElement>('p').textContent = t('offline.p', { site: params.get('site') || 'Nemini' })
const why = params.get('why') || ''
const code = params.get('code') || ''
if (why || code) $<HTMLParagraphElement>('why').textContent = t('offline.why', { why: why || '?', code: code || '?' })

const retry = $<HTMLButtonElement>('retry')
retry.addEventListener('click', () => {
  retry.disabled = true
  location.href = 'nemini-app://retry'
  // a retry that fails brings this page back (new); one that never answers frees the button
  setTimeout(() => { retry.disabled = false }, 8000)
})
retry.focus()
