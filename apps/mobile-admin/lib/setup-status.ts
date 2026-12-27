/** What the Home card says for an open setup. No prices or plan details on mobile. */
export function setupStatusCopy(status: string): { title: string; message: string } {
  switch (status) {
    case "reading":
      return { title: "Reading your files", message: "We email you when your products are ready to check." };
    case "ready_to_check":
      return { title: "Your products are ready to check", message: "Check them and press Create on a computer." };
    case "creating":
      return { title: "Creating your store", message: "We email you when it is done." };
    case "failed":
      return { title: "Your setup needs another try", message: "Open the setup on a computer to try again." };
    case "ready_for_review":
      return { title: "Your setup is ready for review", message: "Review what our team added on a computer." };
    default:
      return { title: "Our team is setting up your store", message: "We email you when it is ready for review." };
  }
}
