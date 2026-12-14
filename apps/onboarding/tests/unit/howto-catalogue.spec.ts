import { expect, test } from "@playwright/test";
import { existsSync, statSync } from "node:fs";
import path from "node:path";
import {
  HOW_TO_VIDEOS,
  minutesLabel,
  minutesOnly,
  recordedVideos,
  videoUrl,
} from "../../../../packages/ui/src/howto/videos";

const DIR = path.join(__dirname, "../../public/video/howto");

test("catalogue has the eight videos in order with unique ids", () => {
  expect(HOW_TO_VIDEOS.map((v) => v.id)).toEqual([
    "add-product", "copy-product", "logo-and-theme", "policies",
    "payments", "shipping", "share-link", "first-order",
  ]);
  expect(HOW_TO_VIDEOS.map((v) => v.order)).toEqual([1, 2, 3, 4, 5, 6, 7, 8]);
  expect(new Set(HOW_TO_VIDEOS.map((v) => v.id)).size).toBe(8);
});

test("every recorded video has its video, poster and captions files", () => {
  for (const v of recordedVideos()) {
    for (const f of [`${v.id}.mp4`, `${v.id}.jpg`, `${v.id}.en.vtt`]) {
      expect(existsSync(path.join(DIR, f)), f).toBe(true);
    }
    expect(statSync(path.join(DIR, `${v.id}.mp4`)).size).toBeLessThanOrEqual(4 * 1024 * 1024);
  }
});

test("minutesLabel rounds up", () => {
  expect(minutesLabel(45)).toBe("Watch how · 1 min");
  expect(minutesLabel(61)).toBe("Watch how · 2 min");
});

test("minutesOnly is just the length", () => {
  expect(minutesOnly(45)).toBe("1 min");
  expect(minutesOnly(61)).toBe("2 min");
});

test("videoUrl uses the base it is given", () => {
  expect(videoUrl("https://dev.mark8ly.com", "payments", "mp4")).toBe("https://dev.mark8ly.com/video/howto/payments.mp4");
  expect(videoUrl("https://dev.mark8ly.com/", "payments", "mp4")).toBe("https://dev.mark8ly.com/video/howto/payments.mp4");
  expect(videoUrl("", "payments", "mp4")).toBe("/video/howto/payments.mp4");
  expect(videoUrl("", "payments", "vtt")).toBe("/video/howto/payments.en.vtt");
});

test("recordedVideos excludes unrecorded entries", () => {
  expect(recordedVideos()).toEqual(HOW_TO_VIDEOS.filter((v) => v.recorded));
});
