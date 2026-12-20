/**
 * BannerShell — reusable shell for full-width admin top banners.
 *
 * Design spec (Paper · Ink · Moss):
 *   - Full-width, hairline-bottom bar. NO shadow. NO boxed card.
 *   - Left-aligned heading (Source Serif 4, semibold) + body (Source Sans 3, ink-700).
 *   - CTA right-aligned, Source Sans, underline on hover, moss-700 text.
 *   - Tone variants:
 *       warning  → amber-bronze left border (3px, --warning token)
 *       danger   → solid --danger surface with white text, so a read-only
 *                  store is unmissable
 *       info     → ink-400 hairline left border only (no accent)
 *
 *
 *   - Dismissible variant: X button at far right with aria-label "Dismiss".
 *   - Icon-free: no lucide icons, no emoji.
 *   - Responsive: single row on desktop, two rows on narrow widths.
 */
'use client'

import * as React from 'react'

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

export type BannerTone = 'warning' | 'highlight' | 'info' | 'danger'

interface BannerCta {
  label: string
  onClick?: () => void
  href?: string
  /** When href is provided, set to "_blank" to open in a new tab. */
  target?: '_blank' | '_self'
  /** Companion to target="_blank"; defaults to "noopener noreferrer" when target="_blank". */
  rel?: string
}

export interface BannerShellProps {
  heading: string
  body: React.ReactNode
  cta?: BannerCta
  tone: BannerTone
  dismissible?: boolean
  onDismiss?: () => void
}

// ---------------------------------------------------------------------------
// Tone styling maps
// ---------------------------------------------------------------------------

const TONE_BORDER: Record<BannerTone, string> = {
  warning: 'border-l-[3px] border-l-[var(--warning)]',
  highlight: 'border-l-[6px] border-l-[var(--warning)]',
  danger: 'border-l-[6px] border-l-[var(--ink-900)]',
  info: 'border-l border-l-[var(--hairline)]',
}

const TONE_BG: Record<BannerTone, string> = {
  warning: 'bg-[var(--paper-200)]',
  // Stronger amber wash: the second, more insistent step before red.
  highlight: 'bg-[color:var(--warning)]/[0.16]',
  // Solid red: the merchant cannot trade and customers cannot order.
  danger: 'bg-[var(--danger)]',
  info: 'bg-[var(--paper-200)]',
}

// Heading colour. Only danger departs from ink-900 — the heading is the
// shortest thing in the banner and the first thing read, so it is where the
// tone earns its keep.
const TONE_HEADING: Record<BannerTone, string> = {
  warning: 'text-[var(--ink-900)]',
  highlight: 'text-[var(--ink-900)]',
  danger: 'text-white',
  info: 'text-[var(--ink-900)]',
}

const TONE_BODY: Record<BannerTone, string> = {
  warning: 'text-[var(--ink-700)]',
  highlight: 'text-[var(--ink-700)]',
  danger: 'text-white/90',
  info: 'text-[var(--ink-700)]',
}

const TONE_CTA: Record<BannerTone, string> = {
  warning: 'text-[var(--moss-700)] focus-visible:outline-[var(--moss-700)]',
  highlight: 'text-[var(--moss-700)] focus-visible:outline-[var(--moss-700)]',
  danger: 'font-semibold text-white focus-visible:outline-white',
  info: 'text-[var(--moss-700)] focus-visible:outline-[var(--moss-700)]',
}

// ---------------------------------------------------------------------------
// Component
// ---------------------------------------------------------------------------

export function BannerShell({
  heading,
  body,
  cta,
  tone,
  dismissible = false,
  onDismiss,
}: BannerShellProps) {
  return (
    <div
      role="status"
      aria-live="polite"
      data-testid="banner-shell"
      data-tone={tone}
      className={[
        'w-full border-b border-b-[var(--hairline)]',
        TONE_BG[tone],
        TONE_BORDER[tone],
      ].join(' ')}
    >
      <div className="mx-auto flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1 px-4 py-3 sm:px-6 lg:px-8">
        {/* Left: heading + body */}
        <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
          <span
            className={[
              'font-serif text-sm font-semibold leading-snug',
              TONE_HEADING[tone],
            ].join(' ')}
          >
            {heading}
          </span>
          <span
            className={['text-sm leading-snug', TONE_BODY[tone]].join(' ')}
          >
            {body}
          </span>
        </div>

        {/* Right: CTA + optional dismiss */}
        <div className="flex shrink-0 items-center gap-4">
          {cta && (
            <CtaElement cta={cta} tone={tone} />
          )}
          {dismissible && (
            <button
              type="button"
              aria-label="Dismiss"
              onClick={onDismiss}
              className={[
                'transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2',
                tone === 'danger'
                  ? 'text-white/80 hover:text-white focus-visible:outline-white'
                  : 'text-[var(--ink-700)] hover:text-[var(--ink-900)] focus-visible:outline-[var(--moss-700)]',
              ].join(' ')}
            >
              <CloseIcon />
            </button>
          )}
        </div>
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

function CtaElement({ cta, tone }: { cta: BannerCta; tone: BannerTone }) {
  const ctaClass = [
    'text-sm font-medium underline underline-offset-2 transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2',
    TONE_CTA[tone],
  ].join(' ')

  if (cta.href) {
    const rel =
      cta.rel ?? (cta.target === '_blank' ? 'noopener noreferrer' : undefined)
    return (
      <a
        href={cta.href}
        target={cta.target}
        rel={rel}
        className={ctaClass}
       
      >
        {cta.label}
      </a>
    )
  }

  return (
    <button
      type="button"
      onClick={cta.onClick}
      className={ctaClass}
     
    >
      {cta.label}
    </button>
  )
}

function CloseIcon() {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      width="16"
      height="16"
      viewBox="0 0 16 16"
      fill="none"
      aria-hidden="true"
    >
      <path
        d="M12 4L4 12M4 4l8 8"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}
