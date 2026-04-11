import { Link } from "react-router-dom";
import { listSavedMatters, removeSavedMatter } from "@/lib/storage";

export function HomePage() {
  const saved = listSavedMatters();

  return (
    <main className="main">
      <section className="card">
        <h2>Start</h2>
        <p className="muted">
          Describe a landlord–tenant situation in Texas, Florida, or California
          in plain English. You get similar cases, a short risk readout, and a
          practical checklist — informational only, not legal advice.
        </p>
        <Link to="/describe" className="btn-primary">
          Describe your situation
        </Link>
      </section>

      <section className="card" style={{ marginTop: "1rem" }}>
        <h2>Saved matters</h2>
        <p className="muted" style={{ marginTop: 0 }}>
          Stored in this browser only (no account in Phase 1).
        </p>
        {saved.length === 0 ? (
          <p className="muted">No saved matters yet.</p>
        ) : (
          <ul className="saved-list">
            {saved.map((s) => (
              <li key={s.matter_id} className="saved-row">
                <div className="saved-meta">
                  <Link
                    to={`/matter/${s.matter_id}/results`}
                    className="saved-link"
                  >
                    {s.issue_type}
                  </Link>
                  <span className="saved-role">{s.role}</span>
                  <p className="saved-preview">{s.narrative_preview}</p>
                  <p className="saved-id">
                    <code>{s.matter_id}</code>
                  </p>
                </div>
                <button
                  type="button"
                  className="btn-ghost"
                  onClick={() => removeSavedMatter(s.matter_id)}
                >
                  Remove
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </main>
  );
}
