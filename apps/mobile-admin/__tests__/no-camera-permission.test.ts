// The app never opens the camera. Declaring it with no visible use is an App
// Review 5.1.1 rejection, and the image-picker plugin adds a default camera and
// microphone prompt unless told not to.
declare const __dirname: string;

const source = require("fs").readFileSync(
  require("path").join(__dirname, "..", "app.config.js"),
  "utf8",
) as string;

describe("no camera or microphone permission", () => {
  it("declares no camera or microphone usage string", () => {
    expect(source).not.toMatch(/NSCameraUsageDescription\s*:/);
    expect(source).not.toMatch(/NSMicrophoneUsageDescription\s*:/);
  });

  it("turns off the image-picker plugin's camera and microphone", () => {
    expect(source).toMatch(
      /\['expo-image-picker',\s*\{\s*cameraPermission:\s*false,\s*microphonePermission:\s*false\s*\}\]/,
    );
  });
});
