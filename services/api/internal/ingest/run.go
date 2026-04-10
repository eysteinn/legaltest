package ingest

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const insertBatchSize = 200

// Options configures a bulk ingest from CourtListener snapshot files.
type Options struct {
	DataDir string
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

// Run streams courts → dockets → clusters → opinions without loading full archives into memory.
func Run(ctx context.Context, db *sql.DB, opt Options) error {
	if opt.DataDir == "" {
		return fmt.Errorf("ingest: data directory is required")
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

	if _, err := db.ExecContext(ctx, `TRUNCATE match_results, corpus_opinions`); err != nil {
		return fmt.Errorf("truncate corpus: %w", err)
	}

	courts, err := loadCourts(courtsPath)
	if err != nil {
		return fmt.Errorf("courts: %w", err)
	}
	docketCourt, txDockets, err := loadDocketCourtMapping(docketsPath, courts)
	if err != nil {
		return fmt.Errorf("dockets: %w", err)
	}
	clusterMeta, err := loadClusterMeta(clustersPath, txDockets, docketCourt, courts)
	if err != nil {
		return fmt.Errorf("clusters: %w", err)
	}
	if err := streamOpinions(ctx, db, opinionsPath, clusterMeta); err != nil {
		return fmt.Errorf("opinions: %w", err)
	}
	return nil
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

func loadCourts(path string) (map[string]courtRow, error) {
	cr, f, err := OpenBZ2CSV(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	header, err := cr.Read()
	if err != nil {
		return nil, err
	}
	idCol, err := MustColumn(header, "id")
	if err != nil {
		return nil, err
	}
	shortCol, err := MustColumn(header, "short_name")
	if err != nil {
		return nil, err
	}
	out := make(map[string]courtRow)
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(rec) <= idCol {
			continue
		}
		id := strings.TrimSpace(rec[idCol])
		if !IsTexasCourt(id) {
			continue
		}
		short := ""
		if len(rec) > shortCol {
			short = rec[shortCol]
		}
		out[id] = courtRow{ID: id, ShortName: short}
	}
	return out, nil
}

func loadDocketCourtMapping(path string, courts map[string]courtRow) (map[int64]string, map[int64]struct{}, error) {
	cr, f, err := OpenBZ2CSV(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	header, err := cr.Read()
	if err != nil {
		return nil, nil, err
	}
	idCol, err := MustColumn(header, "id")
	if err != nil {
		return nil, nil, err
	}
	courtCol, err := MustColumn(header, "court_id")
	if err != nil {
		return nil, nil, err
	}
	docketCourt := make(map[int64]string)
	tx := make(map[int64]struct{})
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if len(rec) <= idCol || len(rec) <= courtCol {
			continue
		}
		did, err := strconv.ParseInt(strings.TrimSpace(rec[idCol]), 10, 64)
		if err != nil {
			continue
		}
		cid := strings.TrimSpace(rec[courtCol])
		if _, ok := courts[cid]; !ok {
			continue
		}
		docketCourt[did] = cid
		tx[did] = struct{}{}
	}
	return docketCourt, tx, nil
}

func loadClusterMeta(path string, txDockets map[int64]struct{}, docketCourt map[int64]string, courts map[string]courtRow) (map[int64]clusterRow, error) {
	cr, f, err := OpenBZ2CSV(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	header, err := cr.Read()
	if err != nil {
		return nil, err
	}
	idCol, err := MustColumn(header, "id")
	if err != nil {
		return nil, err
	}
	docketCol, err := MustColumn(header, "docket_id")
	if err != nil {
		return nil, err
	}
	caseCol := ColumnIndex(header, "case_name_short")
	if caseCol < 0 {
		caseCol, err = MustColumn(header, "case_name")
		if err != nil {
			return nil, err
		}
	}
	precCol, err := MustColumn(header, "precedential_status")
	if err != nil {
		return nil, err
	}
	dateCol, err := MustColumn(header, "date_filed")
	if err != nil {
		return nil, err
	}
	meta := make(map[int64]clusterRow)
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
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
		if _, ok := txDockets[did]; !ok {
			continue
		}
		courtID := docketCourt[did]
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
	return meta, nil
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
}

func streamOpinions(ctx context.Context, db *sql.DB, path string, clusterMeta map[int64]clusterRow) error {
	cr, f, err := OpenBZ2CSV(path)
	if err != nil {
		return err
	}
	defer f.Close()
	header, err := cr.Read()
	if err != nil {
		return err
	}
	idCol, err := MustColumn(header, "id")
	if err != nil {
		return err
	}
	clusterCol, err := MustColumn(header, "cluster_id")
	if err != nil {
		return err
	}
	textCol, err := MustColumn(header, "plain_text")
	if err != nil {
		return err
	}

	var batch []opinionRec
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		stmt := `INSERT INTO corpus_opinions (id, cluster_id, court_id, court_short_name, case_name, opinion_date, citation, precedential_status, plain_text)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT (id) DO NOTHING`
		for _, r := range batch {
			var od interface{}
			if r.OpDate.Valid {
				od = r.OpDate.Time
			}
			_, err := tx.ExecContext(ctx, stmt,
				r.ID, r.ClusterID, r.CourtID, r.CourtShort, r.CaseName, od, nullString(r.Citation), r.Prec, r.PlainText)
			if err != nil {
				_ = tx.Rollback()
				return err
			}
		}
		return tx.Commit()
	}

	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if len(rec) <= idCol || len(rec) <= clusterCol || len(rec) <= textCol {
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
		text := rec[textCol]
		if len(text) > 1_000_000 {
			text = text[:1_000_000]
		}
		or := opinionRec{
			ID: oid, ClusterID: clid, PlainText: text, Citation: "",
			CourtID: cm.CourtID, CourtShort: cm.ShortName, CaseName: cm.CaseName,
			Prec: cm.Prec, OpDate: cm.DateFiled,
		}
		batch = append(batch, or)
		if len(batch) >= insertBatchSize {
			if err := flush(); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if err := flush(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "ingest: Texas clusters=%d, streaming complete\n", len(clusterMeta))
	return nil
}

func nullString(s string) interface{} {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
