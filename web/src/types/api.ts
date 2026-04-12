export type Health = { status: string; env: string };

export type QueryMatter = {
  matter_id: string;
  state: string;
  issue_type: string;
  narrative: string;
  role: "landlord" | "tenant";
  created_at: string;
};

export type MatchResult = {
  matter_id?: string;
  case_id: string;
  similarity_score?: number;
  match_reasons?: string[];
  binding_status: string;
  generated_summary?: string;
  case_name?: string;
  court?: string;
  court_id?: string;
  date?: string;
  citation?: string;
  precedential_level?: string;
  opinion_excerpt?: string;
  state?: string;
  /** Rule-based corpus topic (corpus_opinion_labels), not a court holding */
  case_type?: string;
  /** Which classifier signal won (API / power users) */
  classification_basis?: string;
};

export type SearchResponse = {
  matter_id: string;
  status: string;
  expanded_terms?: string;
  matches: MatchResult[];
  risk_summary?: string;
  checklist?: string[];
  disclaimers?: string[];
};

export const DEFAULT_DISCLAIMERS = [
  "This tool provides general information only. It is not legal advice.",
  "Laws and court rules vary. Consult a licensed attorney before you decide or file anything.",
];
