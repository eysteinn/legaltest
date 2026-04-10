import { useEffect, useState } from "react";

type Health = { status: string; env: string };

type QueryMatter = {
  matter_id: string;
  state: string;
  issue_type: string;
  narrative: string;
  role: "landlord" | "tenant";
  created_at: string;
};

type MatchResult = {
  matter_id: string;
  case_id: string;
  similarity_score: number;
  match_reasons?: string[];
  binding_status: string;
  generated_summary?: string;
};

type SearchResponse = {
  matter_id: string;
  status: string;
  expanded_terms?: string;
  matches: MatchResult[];
  risk_summary?: string;
  checklist?: string[];
  disclaimers?: string[];
};

export function App() {
  const [health, setHealth] = useState<Health | null>(null);
  const [healthErr, setHealthErr] = useState<string | null>(null);

  const [role, setRole] = useState<"landlord" | "tenant">("tenant");
  const [issueType, setIssueType] = useState("eviction");
  const [narrative, setNarrative] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [matter, setMatter] = useState<QueryMatter | null>(null);
  const [search, setSearch] = useState<SearchResponse | null>(null);

  useEffect(() => {
    fetch("/health")
      .then((r) => {
        if (!r.ok) throw new Error(`HTTP ${r.status}`);
        return r.json() as Promise<Health>;
      })
      .then(setHealth)
      .catch((e: Error) => setHealthErr(e.message));
  }, []);

  async function submitIntake(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setSearch(null);
    setMatter(null);
    setBusy(true);
    try {
      const r = await fetch("/v1/matters", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          state: "TX",
          issue_type: issueType,
          narrative,
          role,
        }),
      });
      if (!r.ok) {
        const t = await r.text();
        throw new Error(t || `HTTP ${r.status}`);
      }
      const m = (await r.json()) as QueryMatter;
      setMatter(m);
      const sr = await fetch("/v1/search", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ matter_id: m.matter_id }),
      });
      if (!sr.ok) {
        const t = await sr.text();
        throw new Error(t || `HTTP ${sr.status}`);
      }
      setSearch((await sr.json()) as SearchResponse);
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="app">
      <header className="header">
        <h1>Similar Cases Finder</h1>
        <p className="tagline">
          Texas landlord–tenant triage (informational only — not legal advice).
        </p>
      </header>
      <main className="main">
        <section className="card">
          <h2>API status</h2>
          {healthErr && (
            <p className="error">Backend: {healthErr} (start the Go API on :8080)</p>
          )}
          {health && (
            <p>
              <code>/health</code>: {health.status} ({health.env})
            </p>
          )}
        </section>

        <section className="card" style={{ marginTop: "1rem" }}>
          <h2>Describe your situation</h2>
          <p style={{ fontSize: "0.9rem", color: "#475569", marginTop: 0 }}>
            Phase 1 covers Texas (TX) only. Submitted state is fixed to TX.
          </p>
          <form onSubmit={submitIntake}>
            <div style={{ marginBottom: "0.75rem" }}>
              <label style={{ display: "block", marginBottom: "0.35rem" }}>
                Role
              </label>
              <select
                value={role}
                onChange={(e) =>
                  setRole(e.target.value as "landlord" | "tenant")
                }
              >
                <option value="tenant">Tenant</option>
                <option value="landlord">Landlord / property manager</option>
              </select>
            </div>
            <div style={{ marginBottom: "0.75rem" }}>
              <label style={{ display: "block", marginBottom: "0.35rem" }}>
                Issue type
              </label>
              <input
                type="text"
                value={issueType}
                onChange={(e) => setIssueType(e.target.value)}
                style={{ width: "100%", maxWidth: "24rem" }}
                required
              />
            </div>
            <div style={{ marginBottom: "0.75rem" }}>
              <label style={{ display: "block", marginBottom: "0.35rem" }}>
                What happened?
              </label>
              <textarea
                value={narrative}
                onChange={(e) => setNarrative(e.target.value)}
                rows={6}
                style={{ width: "100%", fontFamily: "inherit" }}
                placeholder="Plain English. No confidential details required for this MVP."
                required
              />
            </div>
            <button type="submit" disabled={busy}>
              {busy ? "Searching…" : "Find similar cases"}
            </button>
          </form>
          {err && <p className="error">{err}</p>}
        </section>

        {matter && (
          <section className="card" style={{ marginTop: "1rem" }}>
            <h2>Matter saved</h2>
            <p style={{ fontSize: "0.9rem", wordBreak: "break-all" }}>
              <code>{matter.matter_id}</code>
            </p>
          </section>
        )}

        {search && (
          <section className="card" style={{ marginTop: "1rem" }}>
            <h2>Results</h2>
            {search.expanded_terms && (
              <p style={{ fontSize: "0.85rem", color: "#475569" }}>
                Search terms used: <code>{search.expanded_terms}</code>
              </p>
            )}
            {search.risk_summary && (
              <div style={{ marginBottom: "1rem" }}>
                <h3 style={{ fontSize: "1rem", margin: "0 0 0.5rem" }}>
                  Risk summary
                </h3>
                <p style={{ margin: 0 }}>{search.risk_summary}</p>
              </div>
            )}
            {search.checklist && search.checklist.length > 0 && (
              <div style={{ marginBottom: "1rem" }}>
                <h3 style={{ fontSize: "1rem", margin: "0 0 0.5rem" }}>
                  Checklist
                </h3>
                <ul style={{ margin: 0, paddingLeft: "1.25rem" }}>
                  {search.checklist.map((c, i) => (
                    <li key={i}>{c}</li>
                  ))}
                </ul>
              </div>
            )}
            {search.disclaimers && search.disclaimers.length > 0 && (
              <div
                style={{
                  background: "#fffbeb",
                  border: "1px solid #fcd34d",
                  borderRadius: "0.35rem",
                  padding: "0.75rem",
                  marginBottom: "1rem",
                  fontSize: "0.9rem",
                }}
              >
                {search.disclaimers.map((d, i) => (
                  <p key={i} style={{ margin: i ? "0.5rem 0 0" : 0 }}>
                    {d}
                  </p>
                ))}
              </div>
            )}
            <h3 style={{ fontSize: "1rem", margin: "0 0 0.5rem" }}>
              Similar cases ({search.matches.length})
            </h3>
            {search.matches.length === 0 && (
              <p>No matches in the indexed Texas corpus yet. Run bulk ingest.</p>
            )}
            <ul style={{ listStyle: "none", padding: 0, margin: 0 }}>
              {search.matches.map((m) => (
                <li
                  key={m.case_id}
                  style={{
                    border: "1px solid #e2e8f0",
                    borderRadius: "0.35rem",
                    padding: "0.75rem",
                    marginBottom: "0.5rem",
                  }}
                >
                  <strong>Case id {m.case_id}</strong> —{" "}
                  <span style={{ color: "#64748b" }}>{m.binding_status}</span>
                  <div style={{ marginTop: "0.35rem", fontSize: "0.95rem" }}>
                    {m.generated_summary || "No summary."}
                  </div>
                </li>
              ))}
            </ul>
          </section>
        )}
      </main>
    </div>
  );
}
