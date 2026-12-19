"use client";

import { useCallback, useRef, useState, type ReactNode } from "react";
import { AlertDialog } from "@tesserix/web";

export interface ConfirmOptions {
  title: string;
  message: string;
  confirmLabel?: string;
  cancelLabel?: string;
}

/** A modal confirmation on the design-system dialog; never the browser's native confirm(). */
export function ConfirmDialog({
  options,
  onConfirm,
  onCancel,
}: {
  options: ConfirmOptions | null;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  return (
    <AlertDialog
      isOpen={options !== null}
      onClose={onCancel}
      title={options?.title ?? ""}
      message={options?.message ?? ""}
      type="confirm"
      confirmLabel={options?.confirmLabel ?? "Confirm"}
      cancelLabel={options?.cancelLabel ?? "Cancel"}
      onConfirm={onConfirm}
      onCancel={onCancel}
    />
  );
}

/** `const { confirm, dialog } = useConfirm()`; render `{dialog}` once, then `if (await confirm({...})) ...`. */
export function useConfirm(): {
  confirm: (options: ConfirmOptions) => Promise<boolean>;
  dialog: ReactNode;
} {
  const [options, setOptions] = useState<ConfirmOptions | null>(null);
  const resolver = useRef<((ok: boolean) => void) | null>(null);

  const settle = useCallback((ok: boolean) => {
    resolver.current?.(ok);
    resolver.current = null;
    setOptions(null);
  }, []);

  const confirm = useCallback((next: ConfirmOptions) => {
    resolver.current?.(false);
    return new Promise<boolean>((resolve) => {
      resolver.current = resolve;
      setOptions(next);
    });
  }, []);

  return { confirm, dialog: <ConfirmDialog options={options} onConfirm={() => settle(true)} onCancel={() => settle(false)} /> };
}
