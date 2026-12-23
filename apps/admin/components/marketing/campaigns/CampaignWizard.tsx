"use client";

import Link from "next/link";
import { recipientCount } from "@/lib/recipient-count";
import { Fragment, useState, useCallback } from "react";
import { useRouter } from "next/navigation";
import dynamic from "next/dynamic";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
  DialogClose,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@tesserix/web";
import type {
  AdminSegment,
  CreateCampaignBody,
} from "@/lib/api/campaigns-api";
import { useToast } from "@/components/feedback/Toaster";

// CampaignEditor wraps TipTap (~120KB gzipped). Lazy-load so it only
// loads when the user lands on step 2 of the wizard, not when the
// campaigns list page simply renders the "New campaign" CTA.
const CampaignEditor = dynamic(
  () => import("./CampaignEditor").then((m) => ({ default: m.CampaignEditor })),
  { ssr: false },
);

// ---------- Templates ----------

interface CampaignTemplate {
  id: string;
  name: string;
  subject: string;
  content: string;
}

const CAMPAIGN_TEMPLATES: CampaignTemplate[] = [
  {
    id: "announce-sale",
    name: "Announce a sale",
    subject: "Big savings await — our biggest sale starts now",
    content: `<h2>Our Biggest Sale of the Season</h2>
<p>For a limited time, enjoy exclusive discounts across our entire collection. Whether you've had your eye on something special or are looking for something new, now is the perfect time.</p>
<p><strong>Shop now and save before it's gone.</strong></p>`,
  },
  {
    id: "re-engage",
    name: "Re-engage inactive customers",
    subject: "We miss you — here's something special",
    content: `<h2>It's Been a While</h2>
<p>We noticed you haven't visited in a while, and we wanted to reach out. Our collection has grown since your last visit, and we think you'll love what's new.</p>
<p><strong>Come back and see what you've been missing.</strong></p>`,
  },
  {
    id: "welcome",
    name: "Welcome new subscribers",
    subject: "Welcome — glad you're here",
    content: `<h2>Welcome to the Family</h2>
<p>Thank you for joining us. We're a small team passionate about quality, and we're glad to have you along for the journey.</p>
<p>As a welcome, here's a look at some of our most popular items to get you started.</p>`,
  },
];

// ---------- Props ----------

interface CampaignWizardProps {
  storeId: string;
  segments: AdminSegment[];
  /** The store's support email; "" when unset, null when it couldn't be loaded. */
  replyTo?: string | null;
}

type ScheduleMode = "now" | "later";

// ---------- Component ----------

export function CampaignWizard({
  storeId,
  segments,
  replyTo = null,
}: CampaignWizardProps) {
  const router = useRouter();
  const { toast } = useToast();
  const [step, setStep] = useState(1);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [showSendDialog, setShowSendDialog] = useState(false);

  // Step 1 — Audience
  const [name, setName] = useState("");
  const [segmentId, setSegmentId] = useState<string>("");

  // Step 2 — Content
  const [subject, setSubject] = useState("");
  const [content, setContent] = useState("");
  const [selectedTemplate, setSelectedTemplate] = useState<string | null>(null);

  // Step 3 — Schedule & Storefront
  const [scheduleMode, setScheduleMode] = useState<ScheduleMode>("now");
  const [scheduledAt, setScheduledAt] = useState("");
  const [showOnStorefront, setShowOnStorefront] = useState(false);
  const [storefrontLabel, setStorefrontLabel] = useState("");

  const selectedSegment = segments.find((s) => s.id === segmentId);

  function applyTemplate(template: CampaignTemplate) {
    setSelectedTemplate(template.id);
    setSubject(template.subject);
    setContent(template.content);
  }

  const canProceedStep1 = name.trim().length > 0;
  const canProceedStep2 = subject.trim().length > 0 && content.trim().length > 0;
  // No support email: the server refuses the send, so don't offer it.
  const needsReplyTo = replyTo === "";
  const canSubmit =
    !needsReplyTo &&
    (scheduleMode === "now" || (scheduleMode === "later" && scheduledAt.length > 0));

  const handleSubmit = useCallback(
    async (mode: "draft" | "send" | "schedule") => {
      setSubmitting(true);
      setError(null);

      const body: CreateCampaignBody = {
        name: name.trim(),
        type: "email",
        subject: subject.trim(),
        content: content.trim(),
        ...(segmentId ? { segment_id: segmentId } : {}),
        show_on_storefront: showOnStorefront,
        ...(showOnStorefront && storefrontLabel.trim()
          ? { storefront_label: storefrontLabel.trim() }
          : {}),
      };

      try {
        // Create via same-origin proxy (server attaches auth headers).
        const createRes = await fetch("/api/marketing/campaigns", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        });
        if (!createRes.ok) {
          const err = await createRes.json().catch(() => null);
          const msg =
            err?.message ?? "Failed to create campaign. Please try again.";
          setError(msg);
          toast.error("Couldn't create campaign", msg);
          setSubmitting(false);
          return;
        }

        const created = await createRes.json();
        const campaignId = created.data.id;

        if (mode === "send") {
          const sendRes = await fetch(
            `/api/marketing/campaigns/${campaignId}/send`,
            { method: "POST" },
          );
          if (!sendRes.ok) {
            const why = ((await sendRes.json().catch(() => null)) as { message?: string } | null)?.message;
            const msg = why && why !== "Something went wrong. Please try again."
              ? `Campaign saved as a draft. ${why}`
              : "Campaign created but failed to send. You can send it from the detail page.";
            setError(msg);
            toast.error("Couldn't send campaign", msg);
            setSubmitting(false);
            return;
          }
        } else if (mode === "schedule") {
          const schedRes = await fetch(
            `/api/marketing/campaigns/${campaignId}/schedule`,
            {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ scheduled_at: scheduledAt }),
            },
          );
          if (!schedRes.ok) {
            const why = ((await schedRes.json().catch(() => null)) as { message?: string } | null)?.message;
            const msg = why && why !== "Something went wrong. Please try again."
              ? `Campaign saved as a draft. ${why}`
              : "Campaign created but failed to schedule. You can schedule it from the detail page.";
            setError(msg);
            toast.error("Couldn't schedule campaign", msg);
            setSubmitting(false);
            return;
          }
        }

        toast.success(
          mode === "send"
            ? "Campaign sent"
            : mode === "schedule"
              ? "Campaign scheduled"
              : "Campaign saved as draft",
        );
        router.push("/marketing/campaigns");
        router.refresh();
      } catch {
        const msg = "An unexpected error occurred. Please try again.";
        setError(msg);
        toast.error("Couldn't save campaign", msg);
        setSubmitting(false);
      }
    },
    [name, subject, content, segmentId, scheduledAt, showOnStorefront, storefrontLabel, router, toast],
  );

  return (
    <div className="space-y-8">
      {/* Progress indicator — flex-1 connector so lines auto-balance
          regardless of label width, and the rail stretches to fill
          the available space instead of hugging the left edge. */}
      <nav
        aria-label={`Step ${step} of 3`}
        className="flex items-center border-y border-border-subtle py-5 text-sm"
      >
        {[1, 2, 3].map((s) => {
          const stepName = s === 1 ? "Audience" : s === 2 ? "Content" : "Schedule";
          const isCurrent = s === step;
          const isDone = s < step;
          const dotClass = isCurrent
            ? "bg-[color:var(--ink-900)] text-[color:var(--paper-200)]"
            : isDone
              ? "bg-[color:var(--moss-700)] text-[color:var(--paper-200)]"
              : "border border-[color:var(--ink-900)]/25 bg-[color:var(--background)] text-foreground-tertiary";
          const labelClass = isCurrent
            ? "text-foreground"
            : isDone
              ? "text-foreground"
              : "text-foreground-tertiary";
          return (
            <Fragment key={s}>
              <div className="flex shrink-0 items-center gap-2.5">
                <span
                  aria-hidden="true"
                  className={`flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold tabular-nums ${dotClass}`}
                >
                  {s}
                </span>
                <span
                  className={`whitespace-nowrap text-[11px] font-semibold uppercase tracking-[0.12em] ${labelClass}`}
                >
                  {stepName}
                </span>
              </div>
              {s < 3 && (
                <span
                  aria-hidden="true"
                  className="mx-4 h-px min-w-6 flex-1 bg-[color:var(--ink-900)]/10"
                />
              )}
            </Fragment>
          );
        })}
      </nav>

      {/* Step 1 — Audience */}
      {step === 1 && (
        <div className="space-y-6">
          <h2 className="font-serif text-2xl font-medium text-ink-900">
            Choose your audience
          </h2>

          <div className="space-y-4">
            <label className="block">
              <span className="text-sm font-medium text-ink-700">
                Campaign name
              </span>
              <input
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="e.g. Summer Sale Announcement"
                className="mt-1 block w-full rounded-md border border-ink-200 bg-background-elevated px-3 py-2 text-sm text-ink-900 placeholder:text-ink-500 focus:border-moss-700 focus:outline-none focus:ring-1 focus:ring-moss-700"
              />
            </label>

            <div className="space-y-1">
              <label
                htmlFor="campaign-segment"
                className="text-sm font-medium text-ink-700"
              >
                Segment
              </label>
              <Select
                value={segmentId || "__all__"}
                onValueChange={(value) =>
                  setSegmentId(value === "__all__" ? "" : value)
                }
              >
                <SelectTrigger id="campaign-segment" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="__all__">All customers</SelectItem>
                  {segments.map((seg) => (
                    <SelectItem key={seg.id} value={seg.id}>
                      {seg.name} ({seg.member_count.toLocaleString()} members)
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {selectedSegment && (
                <p className="text-xs text-ink-500">
                  Estimated {recipientCount(selectedSegment.member_count)}
                </p>
              )}
            </div>
          </div>

          <div className="flex justify-end">
            <button
              onClick={() => setStep(2)}
              disabled={!canProceedStep1}
              className="inline-flex items-center gap-2 rounded-md bg-ink-900 px-4 py-2 text-sm font-medium text-paper-200 transition hover:bg-ink-800 disabled:opacity-50"
            >
              Next
            </button>
          </div>
        </div>
      )}

      {/* Step 2 — Content */}
      {step === 2 && (
        <div className="space-y-6">
          <h2 className="font-serif text-2xl font-medium text-ink-900">
            Create your content
          </h2>

          {/* Starter templates */}
          <div>
            <p className="mb-3 text-sm font-medium text-ink-700">
              Start with a template
            </p>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
              {CAMPAIGN_TEMPLATES.map((t) => (
                <button
                  key={t.id}
                  onClick={() => applyTemplate(t)}
                  className={`rounded-md border p-4 text-left transition ${
                    selectedTemplate === t.id
                      ? "border-moss-700 bg-moss-50"
                      : "border-ink-200 bg-background-elevated hover:border-ink-300"
                  }`}
                >
                  <p className="text-sm font-medium text-ink-900">{t.name}</p>
                  <p className="mt-1 line-clamp-2 text-xs text-ink-500">
                    {t.subject}
                  </p>
                </button>
              ))}
            </div>
          </div>

          <hr className="border-ink-200" />

          <div className="space-y-4">
            <label className="block">
              <span className="text-sm font-medium text-ink-700">
                Subject line
              </span>
              <input
                type="text"
                value={subject}
                onChange={(e) => {
                  setSubject(e.target.value);
                  setSelectedTemplate(null);
                }}
                placeholder="e.g. Big savings await"
                className="mt-1 block w-full rounded-md border border-ink-200 bg-background-elevated px-3 py-2 text-sm text-ink-900 placeholder:text-ink-500 focus:border-moss-700 focus:outline-none focus:ring-1 focus:ring-moss-700"
              />
            </label>

            <div className="space-y-1">
              <span className="text-sm font-medium text-ink-700">Content</span>
              <CampaignEditor
                content={content}
                onChange={(html) => {
                  setContent(html);
                  setSelectedTemplate(null);
                }}
              />
            </div>
          </div>

          <div className="flex justify-between">
            <button
              onClick={() => setStep(1)}
              className="inline-flex items-center gap-2 rounded-md border border-ink-200 bg-background-elevated px-4 py-2 text-sm font-medium text-ink-700 transition hover:bg-ink-50"
            >
              Back
            </button>
            <button
              onClick={() => setStep(3)}
              disabled={!canProceedStep2}
              className="inline-flex items-center gap-2 rounded-md bg-ink-900 px-4 py-2 text-sm font-medium text-paper-200 transition hover:bg-ink-800 disabled:opacity-50"
            >
              Next
            </button>
          </div>
        </div>
      )}

      {/* Step 3 — Schedule */}
      {step === 3 && (
        <div className="space-y-6">
          <h2 className="font-serif text-2xl font-medium text-ink-900">
            Schedule delivery
          </h2>

          {/* Review summary */}
          <div className="rounded-md border border-ink-200 bg-background-elevated p-4 space-y-2">
            <p className="text-sm text-ink-500">
              <span className="font-medium text-ink-700">Campaign:</span>{" "}
              {name}
            </p>
            <p className="text-sm text-ink-500">
              <span className="font-medium text-ink-700">Audience:</span>{" "}
              {selectedSegment ? selectedSegment.name : "All customers"}
            </p>
            <p className="text-sm text-ink-500">
              <span className="font-medium text-ink-700">Subject:</span>{" "}
              {subject}
            </p>
            {replyTo ? (
              <p className="text-sm text-ink-500">
                <span className="font-medium text-ink-700">Replies go to:</span>{" "}
                {replyTo}
              </p>
            ) : replyTo === "" ? (
              <p role="alert" className="text-sm text-[color:var(--signal)]">
                Add a support email before sending, so customers&apos; replies reach you.{" "}
                <Link href="/settings/themes?tab=identity" className="underline underline-offset-2">
                  Add support email
                </Link>
              </p>
            ) : null}
          </div>

          {/* Storefront display */}
          <div className="space-y-3">
            <label className="flex items-center gap-3">
              <input
                type="checkbox"
                checked={showOnStorefront}
                onChange={(e) => setShowOnStorefront(e.target.checked)}
                className="size-4 rounded border-ink-300 accent-moss-700"
              />
              <span className="text-sm text-ink-900">
                Display a promotion bar on your storefront while this campaign
                is active
              </span>
            </label>

            {showOnStorefront && (
              <label className="block max-w-md">
                <span className="text-sm font-medium text-ink-700">
                  Promotion bar text
                </span>
                <input
                  type="text"
                  value={storefrontLabel}
                  onChange={(e) => setStorefrontLabel(e.target.value)}
                  placeholder="e.g. Summer sale — 20% off everything"
                  maxLength={120}
                  className="mt-1 block w-full rounded-md border border-ink-200 bg-background-elevated px-3 py-2 text-sm text-ink-900 placeholder:text-ink-500 focus:border-moss-700 focus:outline-none focus:ring-1 focus:ring-moss-700"
                />
                <p className="mt-1 text-xs text-ink-500">
                  If the campaign has a linked coupon, the code will appear
                  automatically with a copy button.
                </p>
              </label>
            )}
          </div>

          <hr className="border-ink-200" />

          {/* Schedule options */}
          <fieldset className="space-y-3">
            <legend className="text-sm font-medium text-ink-700">
              When to send
            </legend>
            <label className="flex items-center gap-3">
              <input
                type="radio"
                name="schedule"
                value="now"
                checked={scheduleMode === "now"}
                onChange={() => setScheduleMode("now")}
                className="accent-moss-700"
              />
              <span className="text-sm text-ink-900">Send now</span>
            </label>
            <label className="flex items-center gap-3">
              <input
                type="radio"
                name="schedule"
                value="later"
                checked={scheduleMode === "later"}
                onChange={() => setScheduleMode("later")}
                className="accent-moss-700"
              />
              <span className="text-sm text-ink-900">Schedule for later</span>
            </label>

            {scheduleMode === "later" && (
              <label className="mt-2 block max-w-xs">
                <span className="text-sm font-medium text-ink-700">
                  Send date and time
                </span>
                <input
                  type="datetime-local"
                  value={scheduledAt}
                  onChange={(e) => setScheduledAt(e.target.value)}
                  className="mt-1 block w-full rounded-md border border-ink-200 bg-background-elevated px-3 py-2.5 text-sm text-ink-900 focus:border-moss-700 focus:outline-none focus:ring-1 focus:ring-moss-700"
                />
              </label>
            )}
          </fieldset>

          {error && (
            <p className="rounded-md bg-signal-50 px-3 py-2 text-sm text-signal-700">
              {error}
            </p>
          )}

          <div className="flex items-center justify-between">
            <button
              onClick={() => setStep(2)}
              className="inline-flex items-center gap-2 rounded-md border border-ink-200 bg-background-elevated px-4 py-2 text-sm font-medium text-ink-700 transition hover:bg-ink-50"
            >
              Back
            </button>

            <div className="flex gap-3">
              <button
                onClick={() => handleSubmit("draft")}
                disabled={submitting}
                className="inline-flex items-center gap-2 rounded-md border border-ink-200 bg-background-elevated px-4 py-2 text-sm font-medium text-ink-700 transition hover:bg-ink-50 disabled:opacity-50"
              >
                Save as draft
              </button>

              {scheduleMode === "later" ? (
                <button
                  onClick={() => handleSubmit("schedule")}
                  disabled={submitting || !canSubmit}
                  className="inline-flex items-center gap-2 rounded-md bg-ink-900 px-4 py-2 text-sm font-medium text-paper-200 transition hover:bg-ink-800 disabled:opacity-50"
                >
                  {submitting ? "Scheduling..." : "Schedule"}
                </button>
              ) : (
                <button
                  onClick={() => setShowSendDialog(true)}
                  disabled={submitting || needsReplyTo}
                  className="inline-flex items-center gap-2 rounded-md bg-ink-900 px-4 py-2 text-sm font-medium text-paper-200 transition hover:bg-ink-800 disabled:opacity-50"
                >
                  Send now
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Send confirmation dialog */}
      <Dialog open={showSendDialog} onOpenChange={setShowSendDialog}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Send campaign?</DialogTitle>
            <DialogDescription>
              This will send &ldquo;{name}&rdquo; to{" "}
              {selectedSegment
                ? recipientCount(selectedSegment.member_count)
                : "all customers"}
              . This action cannot be undone.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <DialogClose asChild>
              <button className="inline-flex items-center gap-2 rounded-md border border-ink-200 bg-background-elevated px-4 py-2 text-sm font-medium text-ink-700 transition hover:bg-ink-50">
                Cancel
              </button>
            </DialogClose>
            <button
              onClick={() => {
                setShowSendDialog(false);
                handleSubmit("send");
              }}
              disabled={submitting}
              className="inline-flex items-center gap-2 rounded-md bg-ink-900 px-4 py-2 text-sm font-medium text-paper-200 transition hover:bg-ink-800 disabled:opacity-50"
            >
              {submitting ? "Sending..." : "Send now"}
            </button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
