import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { HOW_TO_VIDEOS } from "@repo/ui/howto";

import { HowToVideoList } from "./HowToVideoList";

const videos = HOW_TO_VIDEOS.slice(0, 2).map((v) => ({ ...v, recorded: true }));

afterEach(() => vi.unstubAllEnvs());

describe("HowToVideoList", () => {
  it("lists recorded videos in order with title, length and summary", () => {
    render(<HowToVideoList videos={videos} />);
    const cards = screen.getAllByRole("button");
    expect(cards).toHaveLength(2);
    videos.forEach((v, i) => {
      expect(cards[i]).toHaveTextContent(v.title);
      expect(cards[i]).toHaveTextContent(v.summary);
      expect(cards[i]).toHaveTextContent(/\d+ min|sec/);
    });
  });

  it("every poster image has preload-free markup", () => {
    const { container } = render(<HowToVideoList videos={videos} />);
    expect(container.querySelector("video")).toBeNull();
    for (const img of container.querySelectorAll("img")) expect(img).toHaveAttribute("loading", "lazy");
  });

  it("opens the dialog with the player when a card is clicked", async () => {
    const user = userEvent.setup();
    render(<HowToVideoList videos={videos} />);
    await user.click(screen.getAllByRole("button")[0]!);
    expect(await screen.findByRole("dialog", { name: videos[0]!.title })).toBeInTheDocument();
  });

  it("empty catalogue shows the placeholder line", () => {
    const { container } = render(<HowToVideoList videos={[]} />);
    expect(container).toHaveTextContent("Videos are on their way.");
    expect(screen.queryAllByRole("button")).toHaveLength(0);
  });
});
