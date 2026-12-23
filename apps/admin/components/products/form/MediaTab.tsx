"use client";

import * as React from "react";
import { useCallback, useMemo, useState } from "react";
import dynamic from "next/dynamic";
import { useFieldArray, useFormContext } from "react-hook-form";
import type {
  AdminMediaResponse,
  RecropMediaResult,
  SessionHeaders,
  UpdateMediaInput,
} from "@/lib/api/marketplace-api";
import {
  deleteMediaAction as defaultDeleteMedia,
  recropMediaAction as defaultRecropMedia,
  updateMediaAction as defaultUpdateMedia,
} from "@/app/(admin)/products/media-actions";
import { uploadMediaFile as defaultUploadMediaFile } from "@/components/products/media/mediaUploadClient";
import type { ProductFormValues } from "@/lib/validation/product-form";
import {
  MediaUploader,
  type MediaUploaderProgressItem,
} from "@/components/products/media/MediaUploader";
import type { MediaAction } from "@/components/products/media/MediaCard";
import { MediaCropDialog } from "@/components/products/media/MediaCropDialog";
import { useToast } from "@/components/feedback/Toaster";
import type { CropBox } from "@/components/products/media/cropImage";
import {
  belowMinShortEdge,
  inferMimeFromUrl,
  MIN_RESOLUTION_WARNING,
  readFileDimensions,
} from "@/components/products/media/mediaResolution";

// MediaGrid pulls in dnd-kit (~50KB gzipped). Lazy-load so it only loads
// on the Media tab of the product edit flow, not on every product list
// mount or create-product flow.
const MediaGrid = dynamic(
  () =>
    import("@/components/products/media/MediaGrid").then((m) => ({
      default: m.MediaGrid,
    })),
  { ssr: false },
);

type MutationResult<T> = { ok: true; data: T } | { ok: false; error: { message: string } };

export interface MediaTabDeps {
  uploadMediaFile?: typeof defaultUploadMediaFile;
  recropMedia?: (
    storeId: string,
    productId: string,
    mediaId: string,
    body: {
      crop_box: CropBox;
      rotation?: number;
      filename?: string;
      content_type?: "image/png" | "image/jpeg" | "image/webp";
    },
    session: SessionHeaders,
  ) => Promise<MutationResult<RecropMediaResult>>;
  updateMedia?: (
    storeId: string,
    productId: string,
    mediaId: string,
    body: UpdateMediaInput,
    session: SessionHeaders,
  ) => Promise<MutationResult<true>>;
  deleteMedia?: (
    storeId: string,
    productId: string,
    mediaId: string,
    session: SessionHeaders,
  ) => Promise<MutationResult<true>>;
  putBlob?: (url: string, blob: Blob) => Promise<{ ok: boolean; status: number }>;
}

export interface MediaTabProps extends MediaTabDeps {
  storeId: string;
  productId: string;
  session: SessionHeaders;
}

interface CropTarget {
  mediaId: string;
  sourceUrl: string;
  sourceMimeType: string;
  uploadUrl: string;
  newStorageKey: string;
}

async function defaultPutBlob(
  url: string,
  blob: Blob,
): Promise<{ ok: boolean; status: number }> {
  const res = await fetch(url, { method: "PUT", body: blob });
  return { ok: res.ok, status: res.status };
}

function mediaToField(m: AdminMediaResponse): ProductFormValues["media"] extends (infer U)[] | undefined ? U : never {
  // The finalize-media response omits `variant_id` for product-scope
  // uploads, leaving it as `undefined`. The form's Zod schema requires
  // `z.string().nullable()` (rejects undefined) — coerce here so the
  // form validates and `handleSubmit` actually fires on Save.
  return {
    id: m.id,
    url: m.url,
    alt: m.alt ?? "",
    position: m.position,
    variant_id: m.variant_id ?? null,
    storage_key: m.storage_key,
    // Backend is authoritative for gcs_path_original (AddMedia stamps it
    // from the finalized storage_key). This client-side "" is a form
    // placeholder only and is never sent back on save.
    gcs_path_original: "",
  };
}

export function MediaTab({
  storeId,
  productId,
  session,
  uploadMediaFile = defaultUploadMediaFile,
  recropMedia = defaultRecropMedia,
  updateMedia = defaultUpdateMedia,
  deleteMedia = defaultDeleteMedia,
  putBlob = defaultPutBlob,
}: MediaTabProps): React.ReactElement {
  const { toast } = useToast();
  const { control } = useFormContext<ProductFormValues>();
  const { fields, append, remove, replace, update } = useFieldArray({
    control,
    name: "media",
    keyName: "_rhfKey",
  });

  const [progress, setProgress] = useState<MediaUploaderProgressItem[]>([]);
  const [cropTarget, setCropTarget] = useState<CropTarget | null>(null);

  // Convert field array back to AdminMediaResponse shape for MediaGrid.
  const gridItems = useMemo<AdminMediaResponse[]>(
    () =>
      fields.map((f) => ({
        id: f.id,
        url: f.url,
        storage_key: f.storage_key,
        alt: f.alt ?? "",
        position: f.position,
        media_type: "image",
        variant_id: f.variant_id ?? null,
        width: null,
        height: null,
        bytes: null,
      })),
    [fields],
  );

  const setProgressItem = useCallback(
    (id: string, patch: Partial<MediaUploaderProgressItem>) => {
      setProgress((prev) =>
        prev.map((p) => (p.id === id ? { ...p, ...patch } : p)),
      );
    },
    [],
  );

  const uploadOne = useCallback(
    async (file: File, position: number, progressId: string): Promise<void> => {
      try {
        const result = await uploadMediaFile({
          storeId,
          productId,
          file,
          position,
          onProgress: (pct) => setProgressItem(progressId, { percent: pct }),
        });
        append(mediaToField(result));
        setProgressItem(progressId, { percent: 100, status: "done" });
      } catch (err: unknown) {
        setProgressItem(progressId, {
          status: "error",
          error: err instanceof Error ? err.message : "upload failed",
        });
      }
    },
    [append, productId, storeId, setProgressItem, uploadMediaFile],
  );

  // Dropped files upload untouched — no forced crop, no queue. Cropping
  // stays available only via the per-card recrop action.
  const handleFiles = useCallback(
    (files: File[]) => {
      const start = fields.length;
      void (async () => {
        for (let i = 0; i < files.length; i += 1) {
          const file = files[i]!;
          const progressId = crypto.randomUUID();
          setProgress((p) => [
            ...p,
            { id: progressId, filename: file.name, percent: 0, status: "uploading" },
          ]);
          try {
            const dims = await readFileDimensions(file);
            if (belowMinShortEdge(dims.width, dims.height)) {
              setProgressItem(progressId, { warning: MIN_RESOLUTION_WARNING });
            }
          } catch {
            // Dimension read failed — fail open, skip the advisory.
          }
          await uploadOne(file, start + i, progressId);
        }
      })();
    },
    [fields.length, setProgressItem, uploadOne],
  );

  // Order is saved straight away, like delete. It used to change only the
  // form, and the product save never sends media positions, so a new
  // primary image or a drag reorder was lost on reload.
  const persistOrder = useCallback(
    async (next: AdminMediaResponse[]) => {
      const ordered = next.map((m, i) => ({ ...m, position: i }));
      replace(ordered.map(mediaToField));
      const moved = next.filter((m, i) => m.position !== i);
      const results = await Promise.all(
        moved.map((m) =>
          updateMedia(storeId, productId, m.id, { position: ordered.findIndex((o) => o.id === m.id) }, session),
        ),
      );
      if (results.some((r) => !r.ok)) {
        toast.error("Couldn't save image order", "Please try again.");
      }
    },
    [productId, replace, session, storeId, toast, updateMedia],
  );

  const handleAction = useCallback(
    (action: MediaAction, media: AdminMediaResponse) => {
      if (action === "delete") {
        void (async () => {
          const idx = fields.findIndex((f) => f.id === media.id);
          if (idx >= 0) remove(idx);
          await deleteMedia(storeId, productId, media.id, session);
        })();
        return;
      }
      if (action === "set-primary") {
        const idx = fields.findIndex((f) => f.id === media.id);
        if (idx <= 0) return;
        const next = [...gridItems];
        const moved = next.splice(idx, 1)[0];
        if (!moved) return;
        next.unshift(moved);
        void persistOrder(next);
        return;
      }
      if (action === "crop") {
        void (async () => {
          const start = (contentType: "image/png" | "image/jpeg" | "image/webp") =>
            recropMedia(
              storeId,
              productId,
              media.id,
              {
                crop_box: { x: 0, y: 0, width: 0, height: 0 },
                content_type: contentType,
                filename: `recrop.${contentType.split("/")[1]}`,
              },
              session,
            );
          // The crop is cut from the pristine original, so its type decides
          // the output — not media.url, which after any earlier crop is
          // "recrop.jpg" even for a PNG. Re-encoding a transparent PNG as
          // JPEG turned its background black.
          let sourceMimeType = inferMimeFromUrl(media.url);
          let res = await start(sourceMimeType);
          if (res.ok) {
            const originalMime = inferMimeFromUrl(res.data.source_original_url);
            if (originalMime !== sourceMimeType) {
              sourceMimeType = originalMime;
              res = await start(sourceMimeType);
            }
          }
          if (!res.ok) {
            toast.error("Couldn't start cropping", res.error.message || "Please try again.");
            return;
          }
          setCropTarget({
            mediaId: media.id,
            sourceUrl: res.data.source_original_url,
            sourceMimeType,
            uploadUrl: res.data.upload_url,
            newStorageKey: res.data.new_storage_key,
          });
        })();
      }
    },
    [deleteMedia, fields, gridItems, persistOrder, productId, recropMedia, remove, session, storeId, toast],
  );

  const handleReorder = useCallback(
    (next: AdminMediaResponse[]) => {
      void persistOrder(next);
    },
    [persistOrder],
  );

  const handleCropApply = useCallback(
    async (blob: Blob, _box: CropBox, _rotation: number) => {
      if (!cropTarget) return;
      const target = cropTarget;
      setCropTarget(null);
      URL.revokeObjectURL(target.sourceUrl);

      const putRes = await putBlob(target.uploadUrl, blob);
      if (!putRes.ok) {
        toast.error("Couldn't upload cropped image", "Please try again.");
        return;
      }
      const updateRes = await updateMedia(
        storeId,
        productId,
        target.mediaId,
        { storage_key: target.newStorageKey },
        session,
      );
      if (!updateRes.ok) {
        toast.error("Couldn't save cropped image", updateRes.error.message || "Please try again.");
        return;
      }
      const idx = fields.findIndex((f) => f.id === target.mediaId);
      const current = idx >= 0 ? fields[idx] : undefined;
      if (current) {
        update(idx, {
          id: current.id,
          // The server derives the saved url from storage_key; this only
          // shows the crop now instead of after a reload.
          url: URL.createObjectURL(blob),
          alt: current.alt,
          position: current.position,
          variant_id: current.variant_id,
          storage_key: target.newStorageKey,
          gcs_path_original: current.gcs_path_original,
        });
      }
    },
    [cropTarget, fields, productId, putBlob, session, storeId, update, updateMedia, toast],
  );

  const handleCropCancel = useCallback(() => {
    if (cropTarget) URL.revokeObjectURL(cropTarget.sourceUrl);
    setCropTarget(null);
  }, [cropTarget]);

  return (
    <div className="flex flex-col gap-6">
      <MediaUploader onFiles={handleFiles} progressItems={progress} />
      <MediaGrid items={gridItems} onReorder={handleReorder} onAction={handleAction} />
      {cropTarget ? (
        <MediaCropDialog
          sourceUrl={cropTarget.sourceUrl}
          sourceMimeType={cropTarget.sourceMimeType}
          onApply={handleCropApply}
          onCancel={handleCropCancel}
        />
      ) : null}
    </div>
  );
}
