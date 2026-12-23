import { UploadError, parseRetryAfter } from "@/lib/uploadRetry";

const STALL_MS = 60_000;

/** PUT a file to a presigned URL, reporting byte progress; fetch cannot expose upload progress. */
export function putWithProgress(
  url: string,
  file: File,
  contentType: string,
  onProgress: (loaded: number, total: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    xhr.setRequestHeader("Content-Type", contentType);
    let stall = setTimeout(() => xhr.abort(), STALL_MS);
    xhr.upload.onprogress = (e) => {
      clearTimeout(stall);
      stall = setTimeout(() => xhr.abort(), STALL_MS);
      if (e.lengthComputable) onProgress(e.loaded, e.total);
    };
    xhr.onload = () => {
      clearTimeout(stall);
      if (xhr.status >= 200 && xhr.status < 300) {
        onProgress(file.size, file.size);
        resolve();
      } else {
        reject(new UploadError("The upload didn't go through. Please try again.", xhr.status, parseRetryAfter(xhr.getResponseHeader("Retry-After"))));
      }
    };
    xhr.onerror = () => { clearTimeout(stall); reject(new UploadError("Network error during upload", 0)); };
    xhr.onabort = () => { clearTimeout(stall); reject(new UploadError("Upload stalled", 0)); };
    xhr.send(file);
  });
}
