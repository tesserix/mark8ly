// What the address's state-level field is called where the store ships.
const LABELS: Record<string, string> = {
  CA: "Province or territory",
  AU: "State or territory",
  US: "State",
  IN: "State",
  MY: "State",
  MX: "State",
  GB: "County",
  IE: "County",
};

export function regionLabel(countryCode: string | null | undefined): string {
  return LABELS[(countryCode ?? "").toUpperCase()] ?? "State / Region";
}
