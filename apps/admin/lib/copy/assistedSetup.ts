/** Entry-point copy for Assisted setup (#1438). Plain and short; the page itself holds the detail. */
export const assistedSetupCopy = {
  href: "/support/assisted-setup",
  offer: {
    title: "Ask us to set it up",
    body: "Send us your products and images and our team will create them in your store. You set up payments and shipping yourself.",
    cta: "Get help setting up",
  },
  status: {
    requested: { title: "Setup request sent", body: "Waiting for our team to accept it." },
    in_progress: { title: "Setup in progress", body: "Our team is setting up your store." },
    completed: { title: "Setup completed", body: "Our team has finished setting up your store." },
    cta: "View request",
  },
  helpLink: "Ask us to set up your store",
} as const;
