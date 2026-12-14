import { expect, test } from "@playwright/test";
import { readFileSync } from "node:fs";
import path from "node:path";
import { recordedVideos } from "../../../../packages/ui/src/howto/videos";

const DIR = path.join(__dirname, "../../public/video/howto");
const CUE = /^(\d{2}):(\d{2}):(\d{2})\.(\d{3}) --> (\d{2}):(\d{2}):(\d{2})\.(\d{3})/;

function cueEnds(vtt: string): number[] {
  return vtt.split("\n").flatMap((line) => {
    const m = CUE.exec(line.trim());
    return m ? [Number(m[5]) * 3600 + Number(m[6]) * 60 + Number(m[7]) + Number(m[8]) / 1000] : [];
  });
}

test("every recorded video's captions parse and end within its length", () => {
  for (const v of recordedVideos()) {
    const vtt = readFileSync(path.join(DIR, `${v.id}.en.vtt`), "utf8");
    expect(vtt.startsWith("WEBVTT"), v.id).toBe(true);
    const ends = cueEnds(vtt);
    expect(ends.length, v.id).toBeGreaterThan(0);
    expect(Math.max(...ends), v.id).toBeLessThanOrEqual(v.seconds);
  }
});

test("no non-example.com email in any caption", () => {
  for (const v of recordedVideos()) {
    const vtt = readFileSync(path.join(DIR, `${v.id}.en.vtt`), "utf8");
    const emails = vtt.match(/[\w.+-]+@[\w-]+(\.[\w-]+)+/g) ?? [];
    expect(emails.filter((e) => !e.toLowerCase().endsWith("@example.com")), v.id).toEqual([]);
  }
});
