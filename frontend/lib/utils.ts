import type { Updater } from '@tanstack/vue-table'
import type { Ref } from 'vue'
import { type ClassValue, clsx } from 'clsx'
import { twMerge } from 'tailwind-merge'

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function valueUpdater<T extends Updater<unknown>>(
  updaterOrValue: T,
  ref: Ref
) {
  ref.value =
    typeof updaterOrValue === 'function'
      ? updaterOrValue(ref.value)
      : updaterOrValue
}

export function getInitials(value: string): string {
  return value
    .split(' ')
    .map((n) => n[0])
    .join('')
}

export function formatSlug(value: string): string {
  return value.replaceAll(' ', '-').toLowerCase()
}

/**
 * Formats a timestamp with date and time in the locale of the user, returns
 * the fallback if there is no timestamp.
 */
export function formatDateTime(value?: string, fallback = '—'): string {
  if (!value) {
    return fallback
  }

  const date = new Date(value)

  if (Number.isNaN(date.getTime())) {
    return fallback
  }

  return new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(date)
}

/**
 * Returns the given redirect target if it is a path within this app, else
 * the fallback, so a crafted link cannot send users to another site.
 */
export function safeRedirect(value: unknown, fallback = '/'): string {
  if (
    typeof value === 'string' &&
    value.startsWith('/') &&
    !value.startsWith('//') &&
    !value.includes('\\')
  ) {
    return value
  }

  return fallback
}
