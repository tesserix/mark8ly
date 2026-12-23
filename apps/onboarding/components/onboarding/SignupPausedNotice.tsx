export function SignupPausedNotice({ text, eta }: { text: string; eta: string | null }) {
  return (
    <div role="status" className="rounded-md border border-border-subtle bg-background px-6 py-8">
      <p className="font-serif text-xl text-foreground">{text}</p>
      {eta ? <p className="mt-3 text-sm text-foreground-secondary">{eta}</p> : null}
    </div>
  );
}
