import { useEffect, useState } from "react";
import { Link, useLocation, useParams } from "react-router-dom";
import { CaseTypePill } from "@/components/CaseTypePill";
import type { MatchResult, QueryMatter } from "@/types/api";

export function CaseDetailPage() {
  const { matterId = "", opinionId = "" } = useParams();
  const loc = useLocation();
  const state = loc.state as { matter?: QueryMatter; match?: MatchResult } | undefined;

  const [matter, setMatter] = useState<QueryMatter | null>(state?.matter ?? null);
  const [matchRow, setMatchRow] = useState<MatchResult | null>(state?.match ?? null);
  const [opinion, setOpinion] = useState<MatchResult | null>(null);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;

    async function load() {
      setLoading(true);
      setErr(null);
      try {
        if (!state?.matter && matterId) {
          const mr = await fetch(`/v1/matters/${matterId}`);
          if (mr.ok && !cancelled) {
            setMatter((await mr.json()) as QueryMatter);
          }
        }
        const opRes = await fetch(`/v1/opinions/${opinionId}`);
        if (!opRes.ok) {
          throw new Error((await opRes.text()) || `HTTP ${opRes.status}`);
        }
        const op = (await opRes.json()) as MatchResult;
        if (cancelled) return;
        setOpinion(op);

        if (!state?.match && matterId) {
          const tr = await fetch(`/v1/matters/${matterId}/matches`);
          if (tr.ok) {
            const body = (await tr.json()) as { matches?: MatchResult[] };
            const found = body.matches?.find((x) => x.case_id === opinionId);
            if (!cancelled && found) setMatchRow(found);
          }
        }
      } catch (e) {
        if (!cancelled) {
          setErr(e instanceof Error ? e.message : String(e));
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    void load();
    return () => {
      cancelled = true;
    };
  }, [matterId, opinionId, state?.matter, state?.match]);

  const role = matter?.role;
  const landlordTips = [
    "Document notices, ledgers, and repair history in writing.",
    "Avoid messages that could read as punishment for tenant complaints.",
    "Verify your state’s notice rules and filing timelines before court.",
  ];
  const tenantTips = [
    "Preserve texts, emails, photos, and repair requests with dates.",
    "Know court deadlines; legal aid and tenant-defense orgs can help early.",
    "Rent withholding and repair remedies are fact-specific — get tailored advice.",
  ];

  return (
    <main className="main">
      <p className="back-row">
        <Link
          to={`/matter/${matterId}/results`}
          state={matter ? { matter } : undefined}
        >
          ← Back to results
        </Link>
      </p>

      {loading && <p className="muted">Loading case…</p>}
      {err && <p className="error">{err}</p>}

      {!loading && !err && opinion && (
        <>
          <section className="card">
            <h1 className="case-title">
              {opinion.case_name?.trim()
                ? opinion.case_name
                : `Opinion ${opinion.case_id}`}
            </h1>
            <p className="match-meta">
              {[opinion.court, opinion.date, opinion.citation]
                .filter(Boolean)
                .join(" · ")}
            </p>
            <p className="muted small">
              Corpus id <code>{opinion.case_id}</code>
              {opinion.precedential_level
                ? ` · ${opinion.precedential_level}`
                : ""}
            </p>
            <div className="case-meta-pills">
              <CaseTypePill caseType={opinion.case_type} />
              <span
                className={`binding-pill binding-${opinion.binding_status === "binding" ? "yes" : "no"}`}
              >
                {opinion.binding_status}
              </span>
            </div>
            {opinion.case_type?.trim() && (
              <p className="muted small" style={{ marginTop: "0.65rem", marginBottom: 0 }}>
                Topic tag is assigned automatically from the opinion text and court
                metadata; it is not a court-issued category.
              </p>
            )}
          </section>

          <section className="card" style={{ marginTop: "1rem" }}>
            <h2 className="h3">Summary & excerpt</h2>
            {matchRow?.generated_summary?.trim() && (
              <div style={{ marginBottom: "1rem" }}>
                <p className="muted small" style={{ marginBottom: "0.35rem" }}>
                  Generated summary (from your search)
                </p>
                <p>{matchRow.generated_summary}</p>
              </div>
            )}
            <p className="excerpt">{opinion.opinion_excerpt || "No text excerpt."}</p>
          </section>

          {matchRow?.match_reasons && matchRow.match_reasons.length > 0 && (
            <section className="card" style={{ marginTop: "1rem" }}>
              <h2 className="h3">Why it matched</h2>
              <ul className="checklist">
                {matchRow.match_reasons.map((r, i) => (
                  <li key={i}>{r}</li>
                ))}
              </ul>
            </section>
          )}

          {role && (
            <section className="card" style={{ marginTop: "1rem" }}>
              <h2 className="h3">
                {role === "landlord"
                  ? "Landlord / manager — practical focus"
                  : "Tenant — practical focus"}
              </h2>
              <ul className="checklist">
                {(role === "landlord" ? landlordTips : tenantTips).map((t, i) => (
                  <li key={i}>{t}</li>
                ))}
              </ul>
              <p className="muted small" style={{ marginBottom: 0 }}>
                Framing for workflow only — not legal advice.
              </p>
            </section>
          )}

          <section className="disclaimers" style={{ marginTop: "1rem" }}>
            <p>
              This display is informational. Read the full opinion from official
              sources before relying on it. Consult a licensed attorney in your
              state for your situation.
            </p>
          </section>
        </>
      )}
    </main>
  );
}
