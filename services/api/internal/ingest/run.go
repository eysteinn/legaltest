package ingest

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/eysteinn/legal/api/internal/jurisdiction"
)

const copyBatchSize = 5000

const (
	progressDocketScanEvery         = 100_000
	progressClusterScanEvery        = 100_000
	progressOpinionLogEveryNBatches = 10 // 10 * copyBatchSize = 50_000 inserted rows
	opinionScanProgressEveryNRows   = 2_000_000
)

// Options configures a bulk ingest from CourtListener snapshot files.
type Options struct {
	DataDir string
	DSN     string
	// ReplaceAll, if true, truncates corpus_opinions and match_results before loading (full replace).
	// If false, rows are upserted by opinion id so additional snapshot runs can merge into the corpus.
	ReplaceAll bool
	// MaxOpinions, if > 0, stops the opinions phase after this many rows are upserted (dev / smoke runs).
	// Earlier phases (courts, dockets, clusters) still run fully so cluster lookups stay correct.
	MaxOpinions int64
	// States is a comma-separated list of TX, FL, and/or CA (case-insensitive). Empty means all three.
	States string
}

type courtRow struct {
	ID        string
	ShortName string
}

type clusterRow struct {
	ClusterID int64
	CourtID   string
	ShortName string
	CaseName  string
	Prec      string
	DateFiled sql.NullTime
}

// courtTable interns court_id strings so each unique string is stored only once.
// docketEntry references them by index.
type courtTable struct {
	ids   []string          // index -> court_id
	index map[string]uint16 // court_id -> index
}

func newCourtTable() *courtTable {
	return &courtTable{index: make(map[string]uint16)}
}

func (t *courtTable) intern(courtID string) uint16 {
	if idx, ok := t.index[courtID]; ok {
		return idx
	}
	idx := uint16(len(t.ids))
	t.ids = append(t.ids, courtID)
	t.index[courtID] = idx
	return idx
}

func (t *courtTable) get(idx uint16) string {
	if int(idx) < len(t.ids) {
		return t.ids[idx]
	}
	return ""
}

// docketEntry is a compact representation of docket_id -> court_id.
// With int64 alignment, this struct is 16 bytes regardless of whether the second
// field is uint8 or uint16, so we use uint16 to index up to 65535 unique court IDs.
// 15.8M entries * 16 bytes = ~252 MB (vs ~1.5 GB for map[int64]string).
type docketEntry struct {
	ID       int64
	CourtIdx uint16
}

// docketSet is a sorted slice of docketEntry with a court string table.
type docketSet struct {
	entries []docketEntry
	courts  *courtTable
}

// lookup returns the court_id for a docket ID using binary search, or "" if not found.
func (ds *docketSet) lookup(id int64) string {
	entries := ds.entries
	i := sort.Search(len(entries), func(i int) bool { return entries[i].ID >= id })
	if i < len(entries) && entries[i].ID == id {
		return ds.courts.get(entries[i].CourtIdx)
	}
	return ""
}

func (ds *docketSet) len() int { return len(ds.entries) }

// Run streams courts -> dockets -> clusters -> opinions without loading full archives into memory.
func Run(ctx context.Context, db *sql.DB, opt Options) error {
	start := time.Now()
	if opt.DataDir == "" {
		return fmt.Errorf("ingest: data directory is required")
	}
	if opt.MaxOpinions < 0 {
		return fmt.Errorf("ingest: MaxOpinions must be >= 0")
	}
	stateFilter, statesLabel, err := ParseIngestStates(opt.States)
	if err != nil {
		return err
	}
	courtsPath, err := singleGlob(opt.DataDir, "courts-*.csv.bz2")
	if err != nil {
		return err
	}
	docketsPath, err := singleGlob(opt.DataDir, "dockets-*.csv.bz2")
	if err != nil {
		return err
	}
	clustersPath, err := singleGlob(opt.DataDir, "opinion-clusters-*.csv.bz2")
	if err != nil {
		return err
	}
	opinionsPath, err := singleGlob(opt.DataDir, "opinions-*.csv.bz2")
	if err != nil {
		return err
	}

	log.Printf("ingest: data_dir=%s", opt.DataDir)
	log.Printf("ingest: files courts=%s dockets=%s clusters=%s opinions=%s",
		filepath.Base(courtsPath), filepath.Base(docketsPath), filepath.Base(clustersPath), filepath.Base(opinionsPath))
	snapshot := snapshotFromOpinionsPath(opinionsPath)
	if snapshot != "" {
		log.Printf("ingest: snapshot=%s", snapshot)
	} else {
		log.Printf("ingest: snapshot=(could not parse from opinions filename)")
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if opt.ReplaceAll {
		if _, err := db.ExecContext(ctx, `TRUNCATE match_results, corpus_opinions CASCADE`); err != nil {
			return fmt.Errorf("truncate corpus: %w", err)
		}
		log.Printf("ingest: truncated match_results, corpus_opinions (replace-all mode)")
	} else {
		log.Printf("ingest: merge mode — upserting rows; existing corpus rows not in this snapshot are left unchanged")
	}
	if opt.MaxOpinions > 0 {
		log.Printf("ingest: dev limit max_opinions=%d (opinions phase stops after this many upserts)", opt.MaxOpinions)
	}
	log.Printf("ingest: states=%s", statesLabel)

	courts, rowsRead, cCompRead, cCompTotal, err := loadCourts(ctx, courtsPath, stateFilter)
	if err != nil {
		return fmt.Errorf("courts: %w", err)
	}
	log.Printf("ingest: courts phase done: csv_rows=%d corpus_courts=%d %s",
		rowsRead, len(courts), FmtCompressedProgress(cCompRead, cCompTotal))

	dockets, dCompRead, dCompTotal, err := loadDocketCourtMapping(ctx, docketsPath, courts)
	if err != nil {
		return fmt.Errorf("dockets: %w", err)
	}
	log.Printf("ingest: dockets phase done: docket_to_court_mappings=%d %s",
		dockets.len(), FmtCompressedProgress(dCompRead, dCompTotal))

	clusterMeta, clCompRead, clCompTotal, err := loadClusterMeta(ctx, clustersPath, dockets, courts)
	if err != nil {
		return fmt.Errorf("clusters: %w", err)
	}
	log.Printf("ingest: clusters phase done: clusters_in_corpus=%d %s",
		len(clusterMeta), FmtCompressedProgress(clCompRead, clCompTotal))

	// Free docket data -- no longer needed after cluster phase.
	dockets = nil
	runtime.GC()
	log.Printf("ingest: freed docket lookup data")

	ingestAt := start
	inserted, oCompRead, oCompTotal, err := streamOpinions(ctx, opt.DSN, opinionsPath, clusterMeta, snapshot, ingestAt, opt.MaxOpinions)
	if err != nil {
		return fmt.Errorf("opinions: %w", err)
	}
	log.Printf("ingest: complete: opinion_rows_upserted=%d clusters_in_corpus=%d %s elapsed=%s",
		inserted, len(clusterMeta), FmtCompressedProgress(oCompRead, oCompTotal), time.Since(start).Round(time.Second))

	log.Printf("ingest: populating corpus_search for new opinions...")
	searchStart := time.Now()
	res, err := db.ExecContext(ctx, `
		INSERT INTO corpus_search (opinion_id, search_vector)
		SELECT id, to_tsvector('english', coalesce(plain_text, ''))
		FROM corpus_opinions
		WHERE id NOT IN (SELECT opinion_id FROM corpus_search)
		ON CONFLICT (opinion_id) DO NOTHING`)
	if err != nil {
		return fmt.Errorf("populate corpus_search: %w", err)
	}
	searchRows, _ := res.RowsAffected()
	log.Printf("ingest: corpus_search populated: rows=%d elapsed=%s", searchRows, time.Since(searchStart).Round(time.Second))

	return nil
}

func snapshotFromOpinionsPath(opinionsPath string) string {
	base := filepath.Base(opinionsPath)
	const pfx = "opinions-"
	const sfx = ".csv.bz2"
	if !strings.HasPrefix(base, pfx) || !strings.HasSuffix(base, sfx) {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(base, pfx), sfx)
}

func singleGlob(dir, pattern string) (string, error) {
	matches, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return "", err
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("expected exactly one file matching %s in %s, got %d", pattern, dir, len(matches))
	}
	return matches[0], nil
}

func loadCourts(ctx context.Context, path string, stateFilter map[string]struct{}) (map[string]courtRow, int, int64, int64, error) {
	bz, err := OpenBZ2CSV(path)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	defer bz.Close()
	cr := bz.CSV
	header, err := cr.Read()
	if err != nil {
		return nil, 0, 0, 0, err
	}
	idCol, err := MustColumn(header, "id")
	if err != nil {
		return nil, 0, 0, 0, err
	}
	shortCol, err := MustColumn(header, "short_name")
	if err != nil {
		return nil, 0, 0, 0, err
	}
	out := make(map[string]courtRow)
	rowsRead := 0
	log.Printf("ingest: courts: reading %s", filepath.Base(path))
	for {
		if err := ctx.Err(); err != nil {
			return nil, rowsRead, bz.CompressedBytesRead(), bz.CompressedSize, err
		}
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, rowsRead, bz.CompressedBytesRead(), bz.CompressedSize, err
		}
		rowsRead++
		if len(rec) <= idCol {
			continue
		}
		id := strings.TrimSpace(rec[idCol])
		if !jurisdiction.IsThreeStateCourt(id) {
			continue
		}
		st := jurisdiction.StateFromCourtID(id)
		if st == "" {
			continue
		}
		if _, ok := stateFilter[st]; !ok {
			continue
		}
		short := ""
		if len(rec) > shortCol {
			short = rec[shortCol]
		}
		out[id] = courtRow{ID: id, ShortName: short}
	}
	return out, rowsRead, bz.CompressedBytesRead(), bz.CompressedSize, nil
}

// loadDocketCourtMapping returns a sorted docketSet for dockets whose court is
// in the corpus courts map (TX/FL/CA). Uses ~16 bytes per entry (vs ~80+ for a map).
func loadDocketCourtMapping(ctx context.Context, path string, courts map[string]courtRow) (*docketSet, int64, int64, error) {
	bz, err := OpenBZ2CSV(path)
	if err != nil {
		return nil, 0, 0, err
	}
	defer bz.Close()
	cr := bz.CSV
	header, err := cr.Read()
	if err != nil {
		return nil, 0, 0, err
	}
	idCol, err := MustColumn(header, "id")
	if err != nil {
		return nil, 0, 0, err
	}
	courtCol, err := MustColumn(header, "court_id")
	if err != nil {
		return nil, 0, 0, err
	}

	ct := newCourtTable()
	for cid := range courts {
		ct.intern(cid)
	}

	var entries []docketEntry
	scanned := 0
	log.Printf("ingest: dockets: reading %s (%s)", filepath.Base(path), FmtCompressedProgress(0, bz.CompressedSize))
	for {
		if err := ctx.Err(); err != nil {
			return nil, bz.CompressedBytesRead(), bz.CompressedSize, err
		}
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, bz.CompressedBytesRead(), bz.CompressedSize, err
		}
		scanned++
		if scanned%progressDocketScanEvery == 0 {
			log.Printf("ingest: dockets: scanned_rows=%d docket_mappings=%d %s",
				scanned, len(entries), FmtCompressedProgress(bz.CompressedBytesRead(), bz.CompressedSize))
		}
		if len(rec) <= idCol || len(rec) <= courtCol {
			continue
		}
		did, err := strconv.ParseInt(strings.TrimSpace(rec[idCol]), 10, 64)
		if err != nil {
			continue
		}
		cid := strings.TrimSpace(rec[courtCol])
		idx, ok := ct.index[cid]
		if !ok {
			continue
		}
		entries = append(entries, docketEntry{ID: did, CourtIdx: idx})
	}
	log.Printf("ingest: dockets: scanned_rows=%d docket_mappings=%d (final, sorting...) %s",
		scanned, len(entries), FmtCompressedProgress(bz.CompressedBytesRead(), bz.CompressedSize))

	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })

	return &docketSet{entries: entries, courts: ct}, bz.CompressedBytesRead(), bz.CompressedSize, nil
}

func loadClusterMeta(ctx context.Context, path string, dockets *docketSet, courts map[string]courtRow) (map[int64]clusterRow, int64, int64, error) {
	bz, err := OpenBZ2CSV(path)
	if err != nil {
		return nil, 0, 0, err
	}
	defer bz.Close()
	cr := bz.CSV
	header, err := cr.Read()
	if err != nil {
		return nil, 0, 0, err
	}
	idCol, err := MustColumn(header, "id")
	if err != nil {
		return nil, 0, 0, err
	}
	docketCol, err := MustColumn(header, "docket_id")
	if err != nil {
		return nil, 0, 0, err
	}
	caseCol := ColumnIndex(header, "case_name_short")
	if caseCol < 0 {
		caseCol, err = MustColumn(header, "case_name")
		if err != nil {
			return nil, 0, 0, err
		}
	}
	precCol, err := MustColumn(header, "precedential_status")
	if err != nil {
		return nil, 0, 0, err
	}
	dateCol, err := MustColumn(header, "date_filed")
	if err != nil {
		return nil, 0, 0, err
	}
	meta := make(map[int64]clusterRow)
	scanned := 0
	log.Printf("ingest: clusters: reading %s (%s)", filepath.Base(path), FmtCompressedProgress(0, bz.CompressedSize))
	for {
		if err := ctx.Err(); err != nil {
			return nil, bz.CompressedBytesRead(), bz.CompressedSize, err
		}
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, bz.CompressedBytesRead(), bz.CompressedSize, err
		}
		scanned++
		if scanned%progressClusterScanEvery == 0 {
			log.Printf("ingest: clusters: scanned_rows=%d clusters_in_corpus=%d %s",
				scanned, len(meta), FmtCompressedProgress(bz.CompressedBytesRead(), bz.CompressedSize))
		}
		if len(rec) <= idCol || len(rec) <= docketCol {
			continue
		}
		cid, err := strconv.ParseInt(strings.TrimSpace(rec[idCol]), 10, 64)
		if err != nil {
			continue
		}
		did, err := strconv.ParseInt(strings.TrimSpace(rec[docketCol]), 10, 64)
		if err != nil {
			continue
		}
		courtID := dockets.lookup(did)
		if courtID == "" {
			continue
		}
		crInfo, ok := courts[courtID]
		if !ok {
			continue
		}
		caseName := ""
		if len(rec) > caseCol {
			caseName = rec[caseCol]
		}
		prec := ""
		if len(rec) > precCol {
			prec = rec[precCol]
		}
		var dt sql.NullTime
		if len(rec) > dateCol {
			ds := strings.TrimSpace(rec[dateCol])
			if len(ds) >= 10 {
				t, e := time.Parse("2006-01-02", ds[:10])
				if e == nil {
					dt = sql.NullTime{Time: t, Valid: true}
				}
			}
		}
		meta[cid] = clusterRow{
			ClusterID: cid,
			CourtID:   courtID,
			ShortName: crInfo.ShortName,
			CaseName:  caseName,
			Prec:      prec,
			DateFiled: dt,
		}
	}
	log.Printf("ingest: clusters: scanned_rows=%d clusters_in_corpus=%d (final) %s",
		scanned, len(meta), FmtCompressedProgress(bz.CompressedBytesRead(), bz.CompressedSize))
	return meta, bz.CompressedBytesRead(), bz.CompressedSize, nil
}

type opinionRec struct {
	ID         int64
	ClusterID  int64
	PlainText  string
	Citation   string
	CourtID    string
	CourtShort string
	CaseName   string
	Prec       string
	OpDate     sql.NullTime
	USState    string
}

// streamOpinions uses the pgx COPY protocol to bulk-load opinions via a staging table,
// then upserts into corpus_opinions. This is 50-100x faster than row-by-row INSERT.
// maxOpinions <= 0 means no limit; otherwise stop after that many successful upserts.
func streamOpinions(ctx context.Context, dsn string, path string, clusterMeta map[int64]clusterRow, sourceSnapshot string, ingestedAt time.Time, maxOpinions int64) (int64, int64, int64, error) {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("pgx connect: %w", err)
	}
	defer conn.Close(ctx)

	_, err = conn.Exec(ctx, `CREATE TEMP TABLE staging_opinions (
		id BIGINT,
		cluster_id BIGINT,
		court_id TEXT,
		court_short_name TEXT,
		case_name TEXT,
		opinion_date DATE,
		citation TEXT,
		precedential_status TEXT,
		plain_text TEXT,
		source_snapshot TEXT,
		ingested_at TIMESTAMPTZ,
		us_state TEXT
	)`)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("create staging table: %w", err)
	}

	bz, err := OpenBZ2CSV(path)
	if err != nil {
		return 0, 0, 0, err
	}
	defer bz.Close()
	cr := bz.CSV
	header, err := cr.Read()
	if err != nil {
		return 0, 0, 0, err
	}
	idCol, err := MustColumn(header, "id")
	if err != nil {
		return 0, 0, 0, err
	}
	clusterCol, err := MustColumn(header, "cluster_id")
	if err != nil {
		return 0, 0, 0, err
	}
	if _, err := MustColumn(header, "plain_text"); err != nil {
		return 0, 0, 0, err
	}
	textCols := opinionTextColsFromHeader(header)

	stagingCols := []string{
		"id", "cluster_id", "court_id", "court_short_name", "case_name",
		"opinion_date", "citation", "precedential_status", "plain_text",
		"source_snapshot", "ingested_at", "us_state",
	}

	var snap interface{}
	if strings.TrimSpace(sourceSnapshot) != "" {
		snap = sourceSnapshot
	}

	batch := make([][]interface{}, 0, copyBatchSize)
	var inserted int64
	var batchesCommitted int
	var csvRowsRead int64

	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, err := conn.Exec(ctx, "TRUNCATE staging_opinions")
		if err != nil {
			return fmt.Errorf("truncate staging: %w", err)
		}
		_, err = conn.CopyFrom(ctx,
			pgx.Identifier{"staging_opinions"},
			stagingCols,
			pgx.CopyFromRows(batch),
		)
		if err != nil {
			return fmt.Errorf("copy to staging: %w", err)
		}
		tag, err := conn.Exec(ctx, `
			INSERT INTO corpus_opinions (id, cluster_id, court_id, court_short_name, case_name, opinion_date, citation, precedential_status, plain_text, source_snapshot, ingested_at, us_state)
			SELECT id, cluster_id, court_id, court_short_name, case_name, opinion_date, citation, precedential_status, plain_text, source_snapshot, ingested_at, us_state
			FROM staging_opinions
			ON CONFLICT (id) DO UPDATE SET
				cluster_id = EXCLUDED.cluster_id,
				court_id = EXCLUDED.court_id,
				court_short_name = EXCLUDED.court_short_name,
				case_name = EXCLUDED.case_name,
				opinion_date = EXCLUDED.opinion_date,
				citation = EXCLUDED.citation,
				precedential_status = EXCLUDED.precedential_status,
				plain_text = EXCLUDED.plain_text,
				source_snapshot = EXCLUDED.source_snapshot,
				ingested_at = EXCLUDED.ingested_at,
				us_state = EXCLUDED.us_state`)
		if err != nil {
			return fmt.Errorf("upsert from staging: %w", err)
		}
		inserted += tag.RowsAffected()
		batchesCommitted++
		if batchesCommitted%progressOpinionLogEveryNBatches == 0 {
			log.Printf("ingest: opinions: inserted=%d csv_rows_read=%d batches=%d %s",
				inserted, csvRowsRead, batchesCommitted,
				FmtCompressedProgress(bz.CompressedBytesRead(), bz.CompressedSize))
		}
		return nil
	}

	log.Printf("ingest: opinions: reading %s (clusters_in_corpus=%d; %s)",
		filepath.Base(path), len(clusterMeta), FmtCompressedProgress(0, bz.CompressedSize))
opinionLoop:
	for {
		if err := ctx.Err(); err != nil {
			return inserted, bz.CompressedBytesRead(), bz.CompressedSize, err
		}
		if maxOpinions > 0 && inserted >= maxOpinions {
			log.Printf("ingest: opinions: max_opinions=%d reached (inserted=%d), stopping csv scan early", maxOpinions, inserted)
			break
		}
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return inserted, bz.CompressedBytesRead(), bz.CompressedSize, err
		}
		csvRowsRead++
		if csvRowsRead%int64(opinionScanProgressEveryNRows) == 0 {
			log.Printf("ingest: opinions: csv_rows_read=%d inserted_so_far=%d %s",
				csvRowsRead, inserted, FmtCompressedProgress(bz.CompressedBytesRead(), bz.CompressedSize))
		}
		minRec := textCols.maxIndex()
		if idCol > minRec {
			minRec = idCol
		}
		if clusterCol > minRec {
			minRec = clusterCol
		}
		if len(rec) <= minRec {
			continue
		}
		oid, err := strconv.ParseInt(strings.TrimSpace(rec[idCol]), 10, 64)
		if err != nil {
			continue
		}
		clid, err := strconv.ParseInt(strings.TrimSpace(rec[clusterCol]), 10, 64)
		if err != nil {
			continue
		}
		cm, ok := clusterMeta[clid]
		if !ok {
			continue
		}
		text, ok := opinionPlainTextForRow(rec, textCols)
		if !ok {
			continue
		}

		var od interface{}
		if cm.DateFiled.Valid {
			od = cm.DateFiled.Time
		}

		usState := jurisdiction.StateFromCourtID(cm.CourtID)

		row := []interface{}{
			oid, clid, cm.CourtID, cm.ShortName, cm.CaseName,
			od, nilIfEmpty(""), cm.Prec, text, snap, ingestedAt, nilIfEmpty(usState),
		}
		batch = append(batch, row)

		shouldFlush := len(batch) >= copyBatchSize
		if maxOpinions > 0 && inserted+int64(len(batch)) >= maxOpinions {
			shouldFlush = true
			rem := maxOpinions - inserted
			if rem < 0 {
				rem = 0
			}
			if int64(len(batch)) > rem {
				batch = batch[:rem]
			}
		}
		if shouldFlush && len(batch) > 0 {
			if err := flush(); err != nil {
				return inserted, bz.CompressedBytesRead(), bz.CompressedSize, err
			}
			batch = batch[:0]
			if maxOpinions > 0 && inserted >= maxOpinions {
				log.Printf("ingest: opinions: max_opinions=%d reached after flush", maxOpinions)
				break opinionLoop
			}
		}
	}
	if err := flush(); err != nil {
		return inserted, bz.CompressedBytesRead(), bz.CompressedSize, err
	}
	log.Printf("ingest: opinions: csv_rows_read=%d inserted=%d (final) %s",
		csvRowsRead, inserted, FmtCompressedProgress(bz.CompressedBytesRead(), bz.CompressedSize))
	return inserted, bz.CompressedBytesRead(), bz.CompressedSize, nil
}

func nilIfEmpty(s string) interface{} {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
