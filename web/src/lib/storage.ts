import type { QueryMatter, SearchResponse } from "@/types/api";

const SAVED_KEY = "legal_saved_matters_v1";
const SNAP_PREFIX = "legal_search_snapshot_v1_";

export type SavedMatterRow = {
  matter_id: string;
  issue_type: string;
  narrative_preview: string;
  role: "landlord" | "tenant";
  updated_at: string;
};

function readSaved(): SavedMatterRow[] {
  try {
    const raw = localStorage.getItem(SAVED_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(
      (x): x is SavedMatterRow =>
        typeof x === "object" &&
        x !== null &&
        typeof (x as SavedMatterRow).matter_id === "string",
    );
  } catch {
    return [];
  }
}

function writeSaved(rows: SavedMatterRow[]) {
  localStorage.setItem(SAVED_KEY, JSON.stringify(rows));
}

export function listSavedMatters(): SavedMatterRow[] {
  return readSaved().sort(
    (a, b) => new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime(),
  );
}

export function upsertSavedMatter(row: Omit<SavedMatterRow, "updated_at">) {
  const rows = readSaved().filter((r) => r.matter_id !== row.matter_id);
  rows.push({ ...row, updated_at: new Date().toISOString() });
  writeSaved(rows);
}

export function removeSavedMatter(matterId: string) {
  writeSaved(readSaved().filter((r) => r.matter_id !== matterId));
  localStorage.removeItem(SNAP_PREFIX + matterId);
}

export type SearchSnapshot = {
  matter: QueryMatter;
  search: SearchResponse;
  saved_at: string;
};

export function saveSearchSnapshot(matterId: string, snap: SearchSnapshot) {
  localStorage.setItem(SNAP_PREFIX + matterId, JSON.stringify(snap));
}

export function loadSearchSnapshot(matterId: string): SearchSnapshot | null {
  try {
    const raw = localStorage.getItem(SNAP_PREFIX + matterId);
    if (!raw) return null;
    return JSON.parse(raw) as SearchSnapshot;
  } catch {
    return null;
  }
}
