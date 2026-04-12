import { useEffect, useState } from "react";
import { Link, useLocation, useParams } from "react-router-dom";
import { CaseTypePill } from "@/components/CaseTypePill";
import { loadSearchSnapshot } from "@/lib/storage";
import {
  DEFAULT_DISCLAIMERS,
  type MatchResult,
  type QueryMatter,
  type SearchResponse,
} from "@/types/api";

export function ResultsPage() {
  const { matterId = "" } = useParams();
  const loc = useLocation();

  const [matter, setMatter] = useState<QueryMatter | null>(null);
  const [search, setSearch] = useState<SearchResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [partial, setPartial] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const nav = loc.state as
      | { matter?: QueryMatter; search?: SearchResponse }
      | undefined;

    async function run() {
      if (nav?.matter && nav?.search) {
        if (!cancelled) {
          setMatter(nav.matter);
          setSearch(nav.search);
          setPartial(false);
          setErr(null);
          setLoading(false);
        }
        return;
      }
      const snap = loadSearchSnapshot(matterId);
      if (snap) {
        if (!cancelled) {
          setMatter(snap.matter);
          setSearch(snap.search);
          setPartial(false);
          setErr(null);
          setLoading(false);
        }
        return;
      }
      if (!cancelled) setLoading(true);
      if (!cancelled) setErr(null);
      try {
        const mr = await fetch(`/v1/matters/${matterId}`);
        if (!mr.ok) throw new Error((await mr.text()) || `HTTP ${mr.status}`);
        const tr = await fetch(`/v1/matters/${matterId}/matches`);
        if (!tr.ok) throw new Error((await tr.text()) || `HTTP ${tr.status}`);
        const m = (await mr.json()) as QueryMatter;
        const body = (await tr.json()) as { matches: MatchResult[] };
        if (cancelled) return;
        setMatter(m);
        setSearch({
          matter_id: matterId,
          status: "ok",
          matches: body.matches ?? [],
          disclaimers: DEFAULT_DISCLAIMERS,
        });
        setPartial(true);
      } catch (e) {
        if (!cancelled) {
          setErr(e instanceof Error ? e.message : String(e));
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    void run();
    return () => {
      cancelled = true;
    };
  }, [matterId, loc.state]);

  const disclaimers =
    search?.disclaimers && search.disclaimers.length > 0
      ? search.disclaimers
      : DEFAULT_DISCLAIMERS;

  return (
    <main className="main">
      <p className="back-row">
        <Link to="/">Home</Link>
        {" · "}
        <Link to="/describe">New search</Link>
      </p>

      {loading && <p className="muted">Loading results…</p>}
      {err && <p className="error">{err}</p>}

      {!loading && !err && matter && search && (
        <>
          {partial && (
            <div className="notice-banner">
              Showing stored matches for this matter. Risk summary, expanded
              search terms, and checklist are only available from a fresh search
              on the Describe page (or reload this URL after searching in this
              browser).
            </div>
          )}

          {search.risk_summary && (
            <div className="risk-banner">
              <h2 className="risk-title">Risk summary</h2>
              <p className="risk-body">{search.risk_summary}</p>
            </div>
          )}

          <section className="card">
            <h2>Your matter</h2>
            <p className="muted" style={{ marginTop: 0 }}>
              <strong>Role:</strong> {matter.role} · <strong>Issue:</strong>{" "}
              {matter.issue_type}
            </p>
            <p className="matter-narrative">{matter.narrative}</p>
            <p className="saved-id">
              Matter id <code>{matter.matter_id}</code>
            </p>
          </section>

          <section className="card" style={{ marginTop: "1rem" }}>
            <h2>Results</h2>
            {search.expanded_terms && (
              <p className="muted">
                Search terms used: <code>{search.expanded_terms}</code>
              </p>
            )}
            {search.checklist && search.checklist.length > 0 && (
              <div style={{ marginBottom: "1rem" }}>
                <h3 className="h3">Checklist</h3>
                <ul className="checklist">
                  {search.checklist.map((c, i) => (
                    <li key={i}>{c}</li>
                  ))}
                </ul>
              </div>
            )}
            <div className="disclaimers">
              {disclaimers.map((d, i) => (
                <p key={i}>{d}</p>
              ))}
            </div>
            <h3 className="h3" style={{ marginTop: "1rem" }}>
              Similar cases ({search.matches.length})
            </h3>
            {search.matches.length === 0 && (
              <p className="muted">
                No matches in the indexed corpus for your state yet (ingest not
                run or empty index).
              </p>
            )}
            <ul className="match-list">
              {search.matches.map((m) => (
                <li key={m.case_id} className="match-card">
                  <div className="match-card-head">
                    <Link
                      to={`/matter/${matterId}/case/${m.case_id}`}
                      state={{ matter, match: m }}
                      className="match-title-link"
                    >
                      {m.case_name?.trim()
                        ? m.case_name
                        : `Opinion ${m.case_id}`}
                    </Link>
                    <CaseTypePill caseType={m.case_type} />
                    <span
                      className={`binding-pill binding-${m.binding_status === "binding" ? "yes" : "no"}`}
                    >
                      {m.binding_status}
                    </span>
                  </div>
                  <p className="match-meta">
                    {[m.court, m.date, m.citation].filter(Boolean).join(" · ")}
                  </p>
                  {m.match_reasons && m.match_reasons.length > 0 && (
                    <p className="muted small">
                      Why it matched: {m.match_reasons.join(", ")}
                    </p>
                  )}
                  <p className="match-summary">
                    {m.generated_summary?.trim()
                      ? m.generated_summary
                      : m.opinion_excerpt?.trim()
                        ? m.opinion_excerpt
                        : "No summary yet."}
                  </p>
                </li>
              ))}
            </ul>
          </section>
        </>
      )}
    </main>
  );
}
