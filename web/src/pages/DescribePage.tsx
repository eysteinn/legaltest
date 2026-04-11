import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import {
  saveSearchSnapshot,
  upsertSavedMatter,
} from "@/lib/storage";
import type { QueryMatter, SearchResponse } from "@/types/api";

function previewNarrative(text: string, max = 120) {
  const t = text.replace(/\s+/g, " ").trim();
  if (t.length <= max) return t;
  return t.slice(0, max) + "…";
}

export function DescribePage() {
  const navigate = useNavigate();
  const [role, setRole] = useState<"landlord" | "tenant">("tenant");
  const [usState, setUsState] = useState<"TX" | "FL" | "CA">("TX");
  const [issueType, setIssueType] = useState("eviction");
  const [narrative, setNarrative] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  async function submitIntake(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setBusy(true);
    try {
      const r = await fetch("/v1/matters", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          state: usState,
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
      const sr = await fetch("/v1/search", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ matter_id: m.matter_id }),
      });
      if (!sr.ok) {
        const t = await sr.text();
        throw new Error(t || `HTTP ${sr.status}`);
      }
      const search = (await sr.json()) as SearchResponse;

      const snap = {
        matter: m,
        search,
        saved_at: new Date().toISOString(),
      };
      saveSearchSnapshot(m.matter_id, snap);
      upsertSavedMatter({
        matter_id: m.matter_id,
        issue_type: m.issue_type,
        narrative_preview: previewNarrative(m.narrative),
        role: m.role,
      });

      navigate(`/matter/${m.matter_id}/results`, {
        replace: false,
        state: { matter: m, search },
      });
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="main">
      <p className="back-row">
        <Link to="/">← Home</Link>
      </p>
      <section className="card">
        <h2>Describe your situation</h2>
        <p className="muted" style={{ marginTop: 0 }}>
          Pick your state (Texas, Florida, or California). Search uses opinions
          from that state&apos;s courts only.
        </p>
        <form onSubmit={submitIntake}>
          <div className="field">
            <label htmlFor="state">State</label>
            <select
              id="state"
              value={usState}
              onChange={(e) =>
                setUsState(e.target.value as "TX" | "FL" | "CA")
              }
            >
              <option value="TX">Texas (TX)</option>
              <option value="FL">Florida (FL)</option>
              <option value="CA">California (CA)</option>
            </select>
          </div>
          <div className="field">
            <label htmlFor="role">Role</label>
            <select
              id="role"
              value={role}
              onChange={(e) =>
                setRole(e.target.value as "landlord" | "tenant")
              }
            >
              <option value="tenant">Tenant</option>
              <option value="landlord">Landlord / property manager</option>
            </select>
          </div>
          <div className="field">
            <label htmlFor="issue">Issue type</label>
            <input
              id="issue"
              type="text"
              value={issueType}
              onChange={(e) => setIssueType(e.target.value)}
              required
            />
          </div>
          <div className="field">
            <label htmlFor="narrative">What happened?</label>
            <textarea
              id="narrative"
              value={narrative}
              onChange={(e) => setNarrative(e.target.value)}
              rows={6}
              placeholder="Plain English. Avoid highly sensitive personal details when possible."
              required
            />
          </div>
          <button type="submit" disabled={busy} className="btn-primary">
            {busy ? "Searching…" : "Find similar cases"}
          </button>
        </form>
        {err && <p className="error" style={{ marginTop: "0.75rem" }}>{err}</p>}
      </section>
    </main>
  );
}
