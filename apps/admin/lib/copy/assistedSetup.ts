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
  fromFiles: {
    title: "Already selling somewhere? Bring it all over in minutes",
    body: "Upload your product export or spreadsheet and your photos. We read them, you check what we found, then we create your store.",
    cta: "Set up from your files",
  },
  afterAI: {
    title: "Your store is set up",
    body: "Adding photos and editing are free. Adding more products from a spreadsheet uses a run.",
  },
  ai: {
    reading: { title: "Reading your files", body: "This usually takes under a minute." },
    ready_to_check: { title: "Your products are ready to check", body: "Nothing is added to your store until you press Create." },
    creating: { title: "Creating your store", body: "Adding your products, categories and stock." },
    failed: { title: "Your setup needs another try", body: "We could not finish reading your files." },
    cta: "Continue setup",
  },
} as const;
