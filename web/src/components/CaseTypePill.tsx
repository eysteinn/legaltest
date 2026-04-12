function caseTypeSlug(caseType: string): string {
  return (
    caseType
      .toLowerCase()
      .trim()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-|-$/g, "") || "unknown"
  );
}

type Props = { caseType?: string };

/** Corpus rule-based topic tag (not a court holding). */
export function CaseTypePill({ caseType }: Props) {
  const t = caseType?.trim();
  if (!t) return null;
  return (
    <span
      className={`case-type-pill case-type-${caseTypeSlug(t)}`}
      title="Automated corpus topic tag from text and court metadata"
    >
      {t}
    </span>
  );
}
