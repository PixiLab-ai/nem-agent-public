// The app's own log file: `<app data>/logs/app.log`, beside nemd's `nemd.log`. Everything the main
// process prints goes to the terminal as before AND into this file, and a fault of the main process
// (an uncaught exception, a rejected promise nobody handled, a window's or a helper process's crash)
// is written with its stack — when the app starts from a menu its stderr goes nowhere, so a
// tester's crash used to leave nothing to send (2026-12-11).
//
// Never in it: the key (nothing prints it), a page's content, a window's or an app's name.
//
// The crash wording and the rotation plan are ported from NousResearch/hermes-agent (MIT),
// apps/desktop/electron/crash-forensics.ts and log-rotation.ts — see THIRD_PARTY_NOTICES.md.
import { appendFileSync, mkdirSync, renameSync, rmSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { format } from 'node:util'
import { app } from 'electron'

/** The live file is rotated at this size; three older files are kept (app.log.1 … .3). */
export const LOG_MAX_BYTES = 10 * 1024 * 1024
export const LOG_BACKUP_COUNT = 3
/** Past this the file is a loop's transcript, worth nothing: it and its backups are deleted. */
export const LOG_DISCARD_BYTES = LOG_MAX_BYTES * 4

export const logBackupPath = (base: string, n: number): string => `${base}.${n}`

export type LogRotationOp = ['rm', string] | ['mv', string, string]

/** Pure: the ordered file operations that bound the live log at `base`. [] = nothing to do. */
export function planLogRotation(size: number, base: string): LogRotationOp[] {
  if (size < LOG_MAX_BYTES) return []
  const backups = (n: number) => Array.from({ length: n }, (_, i) => logBackupPath(base, i + 1))
  if (size > LOG_DISCARD_BYTES) return [base, ...backups(LOG_BACKUP_COUNT)].map(p => ['rm', p] as LogRotationOp)
  // drop the oldest, shift each one up, live → .1
  const ops: LogRotationOp[] = [['rm', logBackupPath(base, LOG_BACKUP_COUNT)]]
  for (let i = LOG_BACKUP_COUNT - 1; i >= 1; i--) ops.push(['mv', logBackupPath(base, i), logBackupPath(base, i + 1)])
  ops.push(['mv', base, logBackupPath(base, 1)])
  return ops
}

/** A thrown value in words, the stack when there is one. Pure. */
export function describeCrashReason(reason: unknown): string {
  if (reason instanceof Error) return reason.stack || reason.message || reason.name || 'Error'
  if (typeof reason === 'string') return reason
  try { return JSON.stringify(reason) ?? String(reason) }
  catch { return String(reason) }
}

/** One log line: a UTC timestamp, the level, the text (a multi-line text keeps its lines). Pure. */
export function logLine(at: Date, level: string, text: string): string {
  return `${at.toISOString()} ${level} ${text}\n`
}

let file = ''
let size = 0
let broken = false

export function logsDir(): string { return join(app.getPath('userData'), 'logs') }
/** the app's log file ('' until startLog ran) */
export function logFile(): string { return file }

function rotate() {
  for (const op of planLogRotation(size, file)) {
    try {
      if (op[0] === 'rm') rmSync(op[1], { force: true })
      else renameSync(op[1], op[2])
    }
    catch { /* a missing link of the chain never stops the rest */ }
  }
  try { size = statSync(file).size }
  catch { size = 0 }
}

/** Writes one line to the file; a failure turns the file off for this run and never throws. */
function write(level: string, text: string) {
  if (!file || broken) return
  try {
    const line = logLine(new Date(), level, text)
    if (size + Buffer.byteLength(line) >= LOG_MAX_BYTES) rotate()
    appendFileSync(file, line)
    size += Buffer.byteLength(line)
  }
  catch {
    broken = true // a full disk, a folder that went away: the terminal still gets everything
  }
}

/** Straight to the file (the faults below use it; so can anything that must not depend on console). */
export function logToFile(level: string, text: string) { write(level, text) }

/**
 * Start the file and mirror the console into it. Call once, after the app's data folder is final
 * (main.ts sets a separate one for development and for the demo). What the console prints, and
 * where, is unchanged.
 */
export function startLog(version: string) {
  if (file) return
  try {
    const dir = logsDir()
    mkdirSync(dir, { recursive: true })
    file = join(dir, 'app.log')
    try { size = statSync(file).size }
    catch { size = 0 }
    rotate()
  }
  catch {
    file = ''
    return
  }
  for (const level of ['log', 'info', 'warn', 'error'] as const) {
    const real = console[level].bind(console)
    console[level] = (...args: unknown[]) => {
      real(...args)
      try { write(level === 'log' ? 'info' : level, format(...args)) }
      catch { /* never let logging break the caller */ }
    }
  }
  write('info', `--- Nemini ${version} started (${process.platform} ${process.arch}, electron ${process.versions.electron}${app.isPackaged ? '' : ', development'})`)

  // The monitor event sees an uncaught exception without becoming its handler: Electron's own
  // dialog ("A JavaScript error occurred in the main process") still shows, as before.
  process.on('uncaughtExceptionMonitor', (reason: unknown) => write('error', `[main] uncaught exception: ${describeCrashReason(reason)}`))
  // A rejected promise nobody handled reaches the process as a warning (UnhandledPromiseRejectionWarning,
  // with the stack) or, where the runtime throws for it, as the uncaught exception above. Listening
  // for the warning changes nothing — a listener on 'unhandledRejection' itself would switch Node's
  // own handling off. Other warnings (deprecations) land here too, once each.
  process.on('warning', (w: Error) => write('warn', `[main] ${describeCrashReason(w)}`))
  app.on('render-process-gone', (_e, wc, details) => {
    let which = 'a window'
    try { which = wc.getTitle() === 'Nemini pet' ? 'the pet window' : 'a window' }
    catch { /* the contents are gone */ }
    write('error', `[main] ${which}'s page process is gone: ${details.reason} (exit ${details.exitCode})`)
  })
  app.on('child-process-gone', (_e, details) => {
    write('error', `[main] a ${details.type} process is gone: ${details.reason} (exit ${details.exitCode})`)
  })
}
