import { useEffect, useState } from "react";
import {
  BrowserRouter,
  Navigate,
  NavLink,
  Route,
  Routes,
  useParams,
} from "react-router-dom";
import type { Health } from "@/types/api";
import { CaseDetailPage } from "@/pages/CaseDetailPage";
import { DescribePage } from "@/pages/DescribePage";
import { HomePage } from "@/pages/HomePage";
import { ResultsPage } from "@/pages/ResultsPage";

function CaseDetailRoute() {
  const { matterId = "", opinionId = "" } = useParams();
  return <CaseDetailPage key={`${matterId}-${opinionId}`} />;
}

export function App() {
  const [health, setHealth] = useState<Health | null>(null);
  const [healthErr, setHealthErr] = useState<string | null>(null);

  useEffect(() => {
    fetch("/health")
      .then((r) => {
        if (!r.ok) throw new Error(`HTTP ${r.status}`);
        return r.json() as Promise<Health>;
      })
      .then(setHealth)
      .catch((e: Error) => setHealthErr(e.message));
  }, []);

  return (
    <BrowserRouter>
      <div className="app">
        <header className="header">
          <div className="header-top">
            <h1>
              <NavLink to="/" className="title-link" end>
                Similar Cases Finder
              </NavLink>
            </h1>
            <p className="tagline">
              TX / FL / CA landlord–tenant triage (informational only — not legal
              advice).
            </p>
          </div>
          <nav className="nav" aria-label="Primary">
            <NavLink
              to="/"
              className={({ isActive }) =>
                isActive ? "nav-link nav-link-active" : "nav-link"
              }
              end
            >
              Home
            </NavLink>
            <NavLink
              to="/describe"
              className={({ isActive }) =>
                isActive ? "nav-link nav-link-active" : "nav-link"
              }
            >
              Describe
            </NavLink>
          </nav>
          <p className="api-line" aria-live="polite">
            {healthErr && (
              <span className="api-offline">
                API unreachable ({healthErr}). For local dev, run the Go API on
                :8080 or use Compose.
              </span>
            )}
            {health && !healthErr && (
              <span className="api-ok">
                API <code>{health.status}</code> ({health.env})
              </span>
            )}
          </p>
        </header>

        <Routes>
          <Route path="/" element={<HomePage />} />
          <Route path="/describe" element={<DescribePage />} />
          <Route path="/matter/:matterId/results" element={<ResultsPage />} />
          <Route
            path="/matter/:matterId/case/:opinionId"
            element={<CaseDetailRoute />}
          />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </div>
    </BrowserRouter>
  );
}
