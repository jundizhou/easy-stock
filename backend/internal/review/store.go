package review

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"easy-stock/backend/internal/sqliteutil"
)

type Store struct {
	db *sql.DB
}

func OpenStore(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		path = ":memory:"
	}
	dataSource := path
	if path == ":memory:" {
		dataSource = "file:easy-stock-reviews?mode=memory&cache=shared"
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("create review data directory: %w", err)
		}
	}
	db, err := sqliteutil.Open(dataSource)
	if err != nil {
		return nil, fmt.Errorf("open review database: %w", err)
	}
	store := &Store{db: db}
	if err := store.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS review_journals (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL,
			entry_date TEXT NOT NULL,
			content TEXT NOT NULL,
			revision INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS review_journals_date ON review_journals(entry_date DESC, updated_at DESC, id);
		CREATE TABLE IF NOT EXISTS review_schedule_state (key TEXT PRIMARY KEY, content_json TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS review_summary_checkpoints (
			input_digest TEXT PRIMARY KEY,
			content_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS review_posts (
			id TEXT PRIMARY KEY,
			source TEXT NOT NULL,
			external_id TEXT NOT NULL,
			author_id TEXT NOT NULL,
			author_name TEXT NOT NULL,
			title TEXT NOT NULL,
			digest TEXT NOT NULL DEFAULT '',
			content_text TEXT NOT NULL DEFAULT '',
			cover_url TEXT NOT NULL DEFAULT '',
			original_url TEXT NOT NULL UNIQUE,
			published_at TEXT NOT NULL,
			fetched_at TEXT NOT NULL,
			related_stocks TEXT NOT NULL DEFAULT '[]',
			related_themes TEXT NOT NULL DEFAULT '[]',
			read_status INTEGER NOT NULL DEFAULT 0,
			favorite_status INTEGER NOT NULL DEFAULT 0,
			ai_summary TEXT NOT NULL DEFAULT '',
			ai_key_points TEXT NOT NULL DEFAULT '[]',
			ai_outlook TEXT NOT NULL DEFAULT '',
			ai_analyzed_at TEXT NOT NULL DEFAULT '',
			ai_error TEXT NOT NULL DEFAULT ''
		);
		CREATE INDEX IF NOT EXISTS review_posts_source_time ON review_posts(source, published_at DESC);
		CREATE INDEX IF NOT EXISTS review_posts_author_time ON review_posts(author_id, published_at DESC);
		CREATE TABLE IF NOT EXISTS review_deleted_authors (
			source TEXT NOT NULL,
			author_id TEXT NOT NULL,
			author_name TEXT NOT NULL DEFAULT '',
			deleted_at TEXT NOT NULL,
			PRIMARY KEY(source, author_id)
		);
		CREATE TABLE IF NOT EXISTS review_subscriptions (
			id TEXT PRIMARY KEY,
			source TEXT NOT NULL,
			name TEXT NOT NULL,
			homepage_url TEXT NOT NULL,
			external_id TEXT NOT NULL DEFAULT '',
			config_id TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1,
			last_sync_at TEXT NOT NULL DEFAULT '',
			next_sync_at TEXT NOT NULL DEFAULT '',
			last_status TEXT NOT NULL DEFAULT 'pending',
			last_error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			UNIQUE(source, homepage_url)
		);
		CREATE TABLE IF NOT EXISTS review_daily_summaries (
			trade_date TEXT PRIMARY KEY,
			content_json TEXT NOT NULL,
			article_count INTEGER NOT NULL,
			author_count INTEGER NOT NULL,
			generated_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS review_daily_summary_attempts (
			id TEXT PRIMARY KEY,
			trade_date TEXT NOT NULL,
			window_start TEXT NOT NULL DEFAULT '',
			window_end TEXT NOT NULL DEFAULT '',
			partial INTEGER NOT NULL DEFAULT 0,
			content_json TEXT NOT NULL,
			article_count INTEGER NOT NULL,
			author_count INTEGER NOT NULL,
			generated_at TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS review_daily_summary_attempts_date ON review_daily_summary_attempts(trade_date, generated_at DESC);
		CREATE TABLE IF NOT EXISTS review_daily_summary_jobs (
			trade_date TEXT PRIMARY KEY,
			window_start TEXT NOT NULL DEFAULT '',
			window_end TEXT NOT NULL DEFAULT '',
			freshness_rule TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			stage TEXT NOT NULL,
			completed_authors INTEGER NOT NULL DEFAULT 0,
			total_authors INTEGER NOT NULL DEFAULT 0,
			article_count INTEGER NOT NULL DEFAULT 0,
			message TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			started_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT '',
			completed_at TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE IF NOT EXISTS review_daily_validations (
			summary_date TEXT PRIMARY KEY,
			verification_date TEXT NOT NULL DEFAULT '',
			content_json TEXT NOT NULL,
			score REAL NOT NULL DEFAULT 0,
			coverage REAL NOT NULL DEFAULT 0,
			generated_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS review_daily_validation_jobs (
			summary_date TEXT PRIMARY KEY,
			verification_date TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			stage TEXT NOT NULL,
			message TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			started_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT '',
			completed_at TEXT NOT NULL DEFAULT ''
		);
	`)
	if err != nil {
		return fmt.Errorf("migrate review database: %w", err)
	}
	for _, statement := range []string{
		`ALTER TABLE review_posts ADD COLUMN ai_summary TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE review_posts ADD COLUMN ai_key_points TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE review_posts ADD COLUMN ai_outlook TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE review_posts ADD COLUMN ai_analyzed_at TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE review_posts ADD COLUMN ai_error TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE review_subscriptions ADD COLUMN config_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE review_daily_summary_jobs ADD COLUMN window_start TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE review_daily_summary_jobs ADD COLUMN window_end TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE review_daily_summary_jobs ADD COLUMN freshness_rule TEXT NOT NULL DEFAULT ''`,
	} {
		if _, alterErr := s.db.ExecContext(ctx, statement); alterErr != nil && !strings.Contains(strings.ToLower(alterErr.Error()), "duplicate column") {
			return fmt.Errorf("migrate review database columns: %w", alterErr)
		}
	}
	return nil
}

func (s *Store) UpsertPost(ctx context.Context, post Post) (Post, error) {
	stocks, _ := json.Marshal(nonNilStrings(post.RelatedStocks))
	themes, _ := json.Marshal(nonNilStrings(post.RelatedThemes))
	conflictKey := "original_url"
	if post.Source == XSource {
		// A post ID stays the same if the account changes its handle.
		conflictKey = "id"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO review_posts (
			id, source, external_id, author_id, author_name, title, digest, content_text,
			cover_url, original_url, published_at, fetched_at, related_stocks, related_themes,
			read_status, favorite_status, ai_summary, ai_key_points, ai_outlook, ai_analyzed_at, ai_error
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(`+conflictKey+`) DO UPDATE SET
			source=excluded.source,
			external_id=excluded.external_id,
			author_id=excluded.author_id,
			author_name=excluded.author_name,
			title=excluded.title,
			digest=excluded.digest,
			content_text=excluded.content_text,
			cover_url=excluded.cover_url,
			original_url=excluded.original_url,
			published_at=excluded.published_at,
			fetched_at=excluded.fetched_at,
			related_stocks=CASE WHEN excluded.source='x' AND excluded.related_stocks='[]' THEN review_posts.related_stocks ELSE excluded.related_stocks END,
			related_themes=CASE WHEN excluded.source='x' AND excluded.related_themes='[]' THEN review_posts.related_themes ELSE excluded.related_themes END,
			ai_summary=CASE WHEN excluded.ai_summary != '' THEN excluded.ai_summary ELSE review_posts.ai_summary END,
			ai_key_points=CASE WHEN excluded.ai_key_points != '[]' THEN excluded.ai_key_points ELSE review_posts.ai_key_points END,
			ai_outlook=CASE WHEN excluded.ai_outlook != '' THEN excluded.ai_outlook ELSE review_posts.ai_outlook END,
			ai_analyzed_at=CASE WHEN excluded.ai_analyzed_at != '' THEN excluded.ai_analyzed_at ELSE review_posts.ai_analyzed_at END,
			ai_error=CASE WHEN excluded.source='x' THEN review_posts.ai_error ELSE excluded.ai_error END
	`, post.ID, post.Source, post.ExternalID, post.AuthorID, post.AuthorName, post.Title, post.Digest,
		post.ContentText, post.CoverURL, post.OriginalURL, post.PublishedAt.UTC().Format(time.RFC3339),
		post.FetchedAt.UTC().Format(time.RFC3339), string(stocks), string(themes), boolInt(post.Read), boolInt(post.Favorite),
		post.AISummary, mustJSON(post.AIKeyPoints), post.AIOutlook, formatOptionalTime(post.AIAnalyzedAt), post.AIError)
	if err != nil {
		return Post{}, fmt.Errorf("save review post: %w", err)
	}
	return s.GetPostByURL(ctx, post.OriginalURL)
}

func (s *Store) GetPost(ctx context.Context, id string) (Post, error) {
	return scanPost(s.db.QueryRowContext(ctx, postSelect+` WHERE id = ?`, id))
}

func (s *Store) GetPostByURL(ctx context.Context, originalURL string) (Post, error) {
	return scanPost(s.db.QueryRowContext(ctx, postSelect+` WHERE original_url = ?`, originalURL))
}

func (s *Store) DeletePost(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return sql.ErrNoRows
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM review_posts WHERE id=?`, id)
	if err != nil {
		return fmt.Errorf("delete review post: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted review post count: %w", err)
	}
	if deleted == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM review_summary_checkpoints`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteAuthor(ctx context.Context, source, authorID string) (AuthorDeleteResult, error) {
	source = strings.TrimSpace(source)
	authorID = strings.TrimSpace(authorID)
	if source == "" || authorID == "" {
		return AuthorDeleteResult{}, sql.ErrNoRows
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AuthorDeleteResult{}, fmt.Errorf("begin delete review author: %w", err)
	}
	defer tx.Rollback()

	var authorName string
	if err := tx.QueryRowContext(ctx, `SELECT author_name FROM review_posts WHERE source=? AND author_id=? ORDER BY published_at DESC LIMIT 1`, source, authorID).Scan(&authorName); err != nil {
		return AuthorDeleteResult{}, err
	}
	postRows, err := tx.QueryContext(ctx, `SELECT id,author_name,original_url,published_at FROM review_posts WHERE source=? AND author_id=?`, source, authorID)
	if err != nil {
		return AuthorDeleteResult{}, fmt.Errorf("list review author posts for deletion: %w", err)
	}
	deletedPostIDs := map[string]bool{}
	deletedURLs := map[string]bool{}
	deletedNames := map[string]bool{strings.TrimSpace(authorName): true}
	affectedDates := map[string]bool{}
	var deletedPostTimes []time.Time
	for postRows.Next() {
		var postID, postAuthor, originalURL, publishedRaw string
		if scanErr := postRows.Scan(&postID, &postAuthor, &originalURL, &publishedRaw); scanErr != nil {
			postRows.Close()
			return AuthorDeleteResult{}, fmt.Errorf("scan review author post for deletion: %w", scanErr)
		}
		if id := strings.TrimSpace(postID); id != "" {
			deletedPostIDs[id] = true
		}
		if u := strings.TrimSpace(originalURL); u != "" {
			deletedURLs[u] = true
		}
		if name := strings.TrimSpace(postAuthor); name != "" {
			deletedNames[name] = true
		}
		if publishedAt, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(publishedRaw)); parseErr == nil {
			deletedPostTimes = append(deletedPostTimes, publishedAt)
			affectedDates[publishedAt.UTC().Format("2006-01-02")] = true
			affectedDates[publishedAt.In(shanghaiLocation()).Format("2006-01-02")] = true
			affectedDates[effectiveReviewWindow(publishedAt).TradeDate] = true
		}
	}
	if err := postRows.Close(); err != nil {
		return AuthorDeleteResult{}, fmt.Errorf("close review author posts for deletion: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO review_deleted_authors (source,author_id,author_name,deleted_at)
		VALUES(?,?,?,?) ON CONFLICT(source,author_id) DO UPDATE SET author_name=excluded.author_name,deleted_at=excluded.deleted_at`,
		source, authorID, authorName, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return AuthorDeleteResult{}, fmt.Errorf("remember deleted review author: %w", err)
	}
	postResult, err := tx.ExecContext(ctx, `DELETE FROM review_posts WHERE source=? AND author_id=?`, source, authorID)
	if err != nil {
		return AuthorDeleteResult{}, fmt.Errorf("delete review author posts: %w", err)
	}
	postsDeleted, err := postResult.RowsAffected()
	if err != nil {
		return AuthorDeleteResult{}, fmt.Errorf("read deleted review author post count: %w", err)
	}
	subscriptionsDeleted, err := deleteAuthorSubscriptions(ctx, tx, source, authorID)
	if err != nil {
		return AuthorDeleteResult{}, err
	}
	cacheCleared, err := invalidateAuthorDerivedCaches(ctx, tx, source, deletedNames, deletedPostIDs, deletedURLs, affectedDates, deletedPostTimes)
	if err != nil {
		return AuthorDeleteResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return AuthorDeleteResult{}, fmt.Errorf("commit delete review author: %w", err)
	}
	return AuthorDeleteResult{
		AuthorID: authorID, AuthorName: authorName, Source: source,
		PostsDeleted: postsDeleted, SubscriptionsDeleted: subscriptionsDeleted, SummaryCacheCleared: cacheCleared,
	}, nil
}

func (s *Store) IsAuthorDeleted(ctx context.Context, source, authorID string) (bool, error) {
	var deleted int
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM review_deleted_authors WHERE source=? AND author_id=?)`, strings.TrimSpace(source), strings.TrimSpace(authorID)).Scan(&deleted)
	if err != nil {
		return false, fmt.Errorf("check deleted review author: %w", err)
	}
	return deleted == 1, nil
}

func deleteAuthorSubscriptions(ctx context.Context, tx *sql.Tx, source, authorID string) (int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,name,homepage_url,external_id FROM review_subscriptions WHERE source=?`, source)
	if err != nil {
		return 0, fmt.Errorf("list review author subscriptions: %w", err)
	}
	type subscriptionIdentity struct{ id, name, homepageURL, externalID string }
	items := []subscriptionIdentity{}
	for rows.Next() {
		var item subscriptionIdentity
		if err := rows.Scan(&item.id, &item.name, &item.homepageURL, &item.externalID); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan review author subscription: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close review author subscriptions: %w", err)
	}
	deleted := int64(0)
	for _, item := range items {
		identityID := stableID(source + "\n" + firstValue(item.externalID, item.homepageURL))[:24]
		nameID := stableID(source + "\n" + strings.TrimSpace(item.name))[:24]
		if authorID != identityID && authorID != nameID {
			continue
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM review_subscriptions WHERE id=?`, item.id)
		if err != nil {
			return 0, fmt.Errorf("delete review author subscription: %w", err)
		}
		count, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("read deleted review author subscription count: %w", err)
		}
		deleted += count
	}
	return deleted, nil
}

func (s *Store) HasPostBySourceExternalID(ctx context.Context, source, externalID string) (bool, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM review_posts WHERE source=? AND external_id=?)`, strings.TrimSpace(source), strings.TrimSpace(externalID)).Scan(&exists); err != nil {
		return false, fmt.Errorf("check review post: %w", err)
	}
	return exists == 1, nil
}

func (s *Store) ListPosts(ctx context.Context, query Query) ([]Post, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if source := strings.TrimSpace(query.Source); source != "" && source != "all" {
		where = append(where, "source = ?")
		args = append(args, source)
	}
	if authorID := strings.TrimSpace(query.AuthorID); authorID != "" && authorID != "all" {
		where = append(where, "author_id = ?")
		args = append(args, authorID)
	}
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		where = append(where, `(title LIKE ? OR digest LIKE ? OR content_text LIKE ? OR author_name LIKE ?
			OR EXISTS (SELECT 1 FROM json_each(related_stocks) WHERE value LIKE ?)
			OR EXISTS (SELECT 1 FROM json_each(related_themes) WHERE value LIKE ?))`)
		pattern := "%" + keyword + "%"
		args = append(args, pattern, pattern, pattern, pattern, pattern, pattern)
	}
	condition := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM review_posts WHERE `+condition, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count review posts: %w", err)
	}
	limit := query.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := max(query.Offset, 0)
	rows, err := s.db.QueryContext(ctx, postSelect+` WHERE `+condition+` ORDER BY published_at DESC, fetched_at DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list review posts: %w", err)
	}
	defer rows.Close()
	posts := []Post{}
	for rows.Next() {
		post, scanErr := scanPost(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		posts = append(posts, post)
	}
	return posts, total, rows.Err()
}

func (s *Store) ListPostsBetween(ctx context.Context, start, end time.Time, limit int) ([]Post, error) {
	if limit <= 0 || limit > 1000 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, postSelect+` WHERE published_at >= ? AND published_at < ? ORDER BY published_at DESC, fetched_at DESC LIMIT ?`,
		start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339), limit)
	if err != nil {
		return nil, fmt.Errorf("list review posts between dates: %w", err)
	}
	defer rows.Close()
	posts := []Post{}
	for rows.Next() {
		post, scanErr := scanPost(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		posts = append(posts, post)
	}
	return posts, rows.Err()
}

func (s *Store) SaveDailySummary(ctx context.Context, summary DailySummary) (DailySummary, error) {
	if summary.GeneratedAt.IsZero() {
		summary.GeneratedAt = time.Now().UTC()
	}
	existing, existingErr := s.GetDailySummary(ctx, summary.TradeDate)
	hasExisting := existingErr == nil
	if existingErr != nil && existingErr != sql.ErrNoRows {
		return DailySummary{}, fmt.Errorf("check existing daily review summary: %w", existingErr)
	}
	preserveComplete := hasExisting && !existing.Partial && summary.Partial
	if preserveComplete {
		summary.Limitations = cleanStringList(append(summary.Limitations, "本机已保留同日上一份完整复盘，本次部分结果已另存且未覆盖历史完整版"))
	}
	content, err := json.Marshal(summary)
	if err != nil {
		return DailySummary{}, fmt.Errorf("encode daily review summary: %w", err)
	}
	generatedAtText := summary.GeneratedAt.UTC().Format(time.RFC3339)
	windowStartText := ""
	if !summary.WindowStart.IsZero() {
		windowStartText = summary.WindowStart.UTC().Format(time.RFC3339)
	}
	windowEndText := ""
	if !summary.WindowEnd.IsZero() {
		windowEndText = summary.WindowEnd.UTC().Format(time.RFC3339)
	}
	partialInt := 0
	if summary.Partial {
		partialInt = 1
	}
	attemptID := stableID(fmt.Sprintf("%s\n%s\n%s\n%s\n%d\n%s", summary.TradeDate, windowStartText, windowEndText, generatedAtText, partialInt, string(content)))[:32]
	if _, err := s.db.ExecContext(ctx, `INSERT INTO review_daily_summary_attempts (id,trade_date,window_start,window_end,partial,content_json,article_count,author_count,generated_at)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET content_json=excluded.content_json, article_count=excluded.article_count, author_count=excluded.author_count, generated_at=excluded.generated_at`,
		attemptID, summary.TradeDate, windowStartText, windowEndText, partialInt, string(content), summary.ArticleCount, summary.AuthorCount, generatedAtText); err != nil {
		return DailySummary{}, fmt.Errorf("save daily review summary attempt: %w", err)
	}
	if preserveComplete {
		var savedAttempt DailySummary
		if err := json.Unmarshal(content, &savedAttempt); err != nil {
			return summary, nil
		}
		return savedAttempt, nil
	}
	if hasExisting && !existing.GeneratedAt.IsZero() && existing.GeneratedAt.After(summary.GeneratedAt) {
		return existing, nil
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO review_daily_summaries (trade_date,content_json,article_count,author_count,generated_at)
		VALUES(?,?,?,?,?) ON CONFLICT(trade_date) DO UPDATE SET content_json=excluded.content_json, article_count=excluded.article_count, author_count=excluded.author_count, generated_at=excluded.generated_at`,
		summary.TradeDate, string(content), summary.ArticleCount, summary.AuthorCount, generatedAtText)
	if err != nil {
		return DailySummary{}, fmt.Errorf("save daily review summary: %w", err)
	}
	saved, err := s.GetDailySummary(ctx, summary.TradeDate)
	if err != nil {
		return DailySummary{}, err
	}
	if hasExisting && dailySummaryHash(existing) != dailySummaryHash(saved) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM review_daily_validations WHERE summary_date=?`, summary.TradeDate)
		_, _ = s.db.ExecContext(ctx, `DELETE FROM review_daily_validation_jobs WHERE summary_date=?`, summary.TradeDate)
	}
	return saved, nil
}

func (s *Store) GetLatestDailySummaryAttemptForWindow(ctx context.Context, tradeDate string, start, end time.Time) (DailySummary, error) {
	var content string
	err := s.db.QueryRowContext(ctx, `SELECT content_json FROM review_daily_summary_attempts WHERE trade_date=? AND window_start=? AND window_end=? ORDER BY generated_at DESC LIMIT 1`,
		strings.TrimSpace(tradeDate), start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339)).Scan(&content)
	if err != nil {
		return DailySummary{}, err
	}
	var summary DailySummary
	if err := json.Unmarshal([]byte(content), &summary); err != nil {
		return DailySummary{}, fmt.Errorf("decode daily review summary attempt: %w", err)
	}
	return summary, nil
}

func invalidateAuthorDerivedCaches(
	ctx context.Context,
	tx *sql.Tx,
	source string,
	deletedNames, deletedPostIDs, deletedURLs, affectedDates map[string]bool,
	deletedPostTimes []time.Time,
) (bool, error) {
	sourceDisplay := strings.TrimSpace(sourceName(source))
	matchesSource := func(candidate string) bool {
		c := strings.TrimSpace(candidate)
		if c == "" {
			return true
		}
		return strings.EqualFold(c, source) || (sourceDisplay != "" && strings.EqualFold(c, sourceDisplay))
	}
	summaryDependsOnAuthor := func(summary DailySummary) bool {
		hasProvenance := len(summary.Sources) > 0 || len(summary.AuthorViews) > 0 || len(summary.Authors) > 0
		if hasProvenance {
			for _, src := range summary.Sources {
				if (src.PostID != "" && deletedPostIDs[strings.TrimSpace(src.PostID)]) ||
					(src.URL != "" && deletedURLs[strings.TrimSpace(src.URL)]) ||
					(matchesSource(src.Source) && deletedNames[strings.TrimSpace(src.Author)]) {
					return true
				}
			}
			for _, view := range summary.AuthorViews {
				if matchesSource(view.Source) && deletedNames[strings.TrimSpace(view.Author)] {
					return true
				}
				for _, src := range view.Sources {
					if (src.PostID != "" && deletedPostIDs[strings.TrimSpace(src.PostID)]) ||
						(src.URL != "" && deletedURLs[strings.TrimSpace(src.URL)]) ||
						(matchesSource(src.Source) && deletedNames[strings.TrimSpace(src.Author)]) {
						return true
					}
				}
			}
			if len(summary.Sources) == 0 && len(summary.AuthorViews) == 0 {
				for _, name := range summary.Authors {
					if deletedNames[strings.TrimSpace(name)] {
						return true
					}
				}
			}
			return false
		}
		if !summary.WindowStart.IsZero() && !summary.WindowEnd.IsZero() {
			for _, ts := range deletedPostTimes {
				if !ts.Before(summary.WindowStart) && ts.Before(summary.WindowEnd) {
					return true
				}
			}
		}
		return affectedDates[strings.TrimSpace(summary.TradeDate)]
	}

	invalidatedDates := map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT trade_date, content_json FROM review_daily_summaries`)
	if err != nil {
		return false, fmt.Errorf("scan review summaries for author invalidation: %w", err)
	}
	for rows.Next() {
		var tradeDate, raw string
		if scanErr := rows.Scan(&tradeDate, &raw); scanErr != nil {
			rows.Close()
			return false, fmt.Errorf("read review summary for author invalidation: %w", scanErr)
		}
		var summary DailySummary
		if unmarshalErr := json.Unmarshal([]byte(raw), &summary); unmarshalErr != nil {
			if affectedDates[tradeDate] {
				invalidatedDates[tradeDate] = true
			}
			continue
		}
		if summary.TradeDate == "" {
			summary.TradeDate = tradeDate
		}
		if summaryDependsOnAuthor(summary) {
			invalidatedDates[tradeDate] = true
		}
	}
	if err := rows.Close(); err != nil {
		return false, fmt.Errorf("close review summaries for author invalidation: %w", err)
	}

	attemptRows, err := tx.QueryContext(ctx, `SELECT id, trade_date, content_json FROM review_daily_summary_attempts`)
	if err != nil {
		return false, fmt.Errorf("scan review summary attempts for author invalidation: %w", err)
	}
	var attemptIDsToDelete []string
	for attemptRows.Next() {
		var id, tradeDate, raw string
		if scanErr := attemptRows.Scan(&id, &tradeDate, &raw); scanErr != nil {
			attemptRows.Close()
			return false, fmt.Errorf("read review summary attempt for author invalidation: %w", scanErr)
		}
		var summary DailySummary
		if unmarshalErr := json.Unmarshal([]byte(raw), &summary); unmarshalErr != nil {
			if affectedDates[tradeDate] {
				attemptIDsToDelete = append(attemptIDsToDelete, id)
			}
			continue
		}
		if summary.TradeDate == "" {
			summary.TradeDate = tradeDate
		}
		if summaryDependsOnAuthor(summary) {
			attemptIDsToDelete = append(attemptIDsToDelete, id)
		}
	}
	if err := attemptRows.Close(); err != nil {
		return false, fmt.Errorf("close review summary attempts for author invalidation: %w", err)
	}

	clearedAny := false
	for tradeDate := range invalidatedDates {
		for _, stmt := range []struct{ table, col string }{
			{"review_daily_summaries", "trade_date"},
			{"review_daily_summary_attempts", "trade_date"},
			{"review_daily_summary_jobs", "trade_date"},
			{"review_daily_validations", "summary_date"},
			{"review_daily_validation_jobs", "summary_date"},
		} {
			res, execErr := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s=?`, stmt.table, stmt.col), tradeDate)
			if execErr != nil {
				return false, fmt.Errorf("clear review summary cache %s for %s: %w", stmt.table, tradeDate, execErr)
			}
			if n, _ := res.RowsAffected(); n > 0 {
				clearedAny = true
			}
		}
	}
	for _, attemptID := range attemptIDsToDelete {
		res, execErr := tx.ExecContext(ctx, `DELETE FROM review_daily_summary_attempts WHERE id=?`, attemptID)
		if execErr != nil {
			return false, fmt.Errorf("clear review summary attempt %s: %w", attemptID, execErr)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			clearedAny = true
		}
	}
	for tradeDate := range affectedDates {
		if invalidatedDates[tradeDate] {
			continue
		}
		var hasSummary int
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM review_daily_summaries WHERE trade_date=?)`, tradeDate).Scan(&hasSummary); err == nil && hasSummary == 0 {
			if res, execErr := tx.ExecContext(ctx, `DELETE FROM review_daily_summary_jobs WHERE trade_date=?`, tradeDate); execErr == nil {
				if n, _ := res.RowsAffected(); n > 0 {
					clearedAny = true
				}
			}
		}
	}
	cpRes, err := tx.ExecContext(ctx, `DELETE FROM review_summary_checkpoints`)
	if err != nil {
		return false, fmt.Errorf("clear review summary checkpoints: %w", err)
	}
	if n, _ := cpRes.RowsAffected(); n > 0 {
		clearedAny = true
	}
	return clearedAny, nil
}

func (s *Store) GetDailySummary(ctx context.Context, tradeDate string) (DailySummary, error) {
	var content string
	if err := s.db.QueryRowContext(ctx, `SELECT content_json FROM review_daily_summaries WHERE trade_date=?`, strings.TrimSpace(tradeDate)).Scan(&content); err != nil {
		return DailySummary{}, err
	}
	var summary DailySummary
	if err := json.Unmarshal([]byte(content), &summary); err != nil {
		return DailySummary{}, fmt.Errorf("decode daily review summary: %w", err)
	}
	return summary, nil
}

func (s *Store) ListDailySummaries(ctx context.Context, limit, offset int) ([]DailySummaryHistoryItem, int, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM review_daily_summaries`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT trade_date,article_count,author_count,generated_at,content_json FROM review_daily_summaries ORDER BY trade_date DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]DailySummaryHistoryItem, 0)
	for rows.Next() {
		var item DailySummaryHistoryItem
		var generatedAt, raw string
		if err := rows.Scan(&item.TradeDate, &item.ArticleCount, &item.AuthorCount, &generatedAt, &raw); err != nil {
			return nil, 0, err
		}
		item.GeneratedAt, err = time.Parse(time.RFC3339, generatedAt)
		if err != nil {
			return nil, 0, fmt.Errorf("decode daily review summary generation time: %w", err)
		}
		var meta struct {
			WindowEnd time.Time `json:"window_end"`
			Partial   bool      `json:"partial"`
		}
		if json.Unmarshal([]byte(raw), &meta) == nil {
			item.WindowEnd = meta.WindowEnd
			item.Partial = meta.Partial
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (s *Store) LatestDailySummaryBefore(ctx context.Context, beforeDate string) (DailySummary, error) {
	var content string
	query := `SELECT content_json FROM review_daily_summaries`
	args := []any{}
	if strings.TrimSpace(beforeDate) != "" {
		query += ` WHERE trade_date < ?`
		args = append(args, strings.TrimSpace(beforeDate))
	}
	query += ` ORDER BY trade_date DESC LIMIT 1`
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&content); err != nil {
		return DailySummary{}, err
	}
	var summary DailySummary
	if err := json.Unmarshal([]byte(content), &summary); err != nil {
		return DailySummary{}, fmt.Errorf("decode latest daily review summary: %w", err)
	}
	return summary, nil
}

func (s *Store) SaveDailyValidation(ctx context.Context, validation DailyValidation) (DailyValidation, error) {
	content, err := json.Marshal(validation)
	if err != nil {
		return DailyValidation{}, fmt.Errorf("encode daily review validation: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO review_daily_validations (summary_date,verification_date,content_json,score,coverage,generated_at)
		VALUES(?,?,?,?,?,?) ON CONFLICT(summary_date) DO UPDATE SET verification_date=excluded.verification_date, content_json=excluded.content_json, score=excluded.score, coverage=excluded.coverage, generated_at=excluded.generated_at`,
		validation.SummaryDate, validation.VerificationDate, string(content), validation.Score, validation.Coverage, validation.GeneratedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return DailyValidation{}, fmt.Errorf("save daily review validation: %w", err)
	}
	return s.GetDailyValidation(ctx, validation.SummaryDate)
}

func (s *Store) GetDailyValidation(ctx context.Context, summaryDate string) (DailyValidation, error) {
	var content string
	if err := s.db.QueryRowContext(ctx, `SELECT content_json FROM review_daily_validations WHERE summary_date=?`, strings.TrimSpace(summaryDate)).Scan(&content); err != nil {
		return DailyValidation{}, err
	}
	var validation DailyValidation
	if err := json.Unmarshal([]byte(content), &validation); err != nil {
		return DailyValidation{}, fmt.Errorf("decode daily review validation: %w", err)
	}
	return validation, nil
}

func (s *Store) SaveDailyValidationJob(ctx context.Context, job DailyValidationJob) (DailyValidationJob, error) {
	now := time.Now().UTC()
	if job.UpdatedAt.IsZero() {
		job.UpdatedAt = now
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO review_daily_validation_jobs (
		summary_date,verification_date,status,stage,message,error,started_at,updated_at,completed_at
	) VALUES (?,?,?,?,?,?,?,?,?) ON CONFLICT(summary_date) DO UPDATE SET
		verification_date=excluded.verification_date, status=excluded.status, stage=excluded.stage,
		message=excluded.message, error=excluded.error, started_at=excluded.started_at,
		updated_at=excluded.updated_at, completed_at=excluded.completed_at`,
		job.SummaryDate, job.VerificationDate, job.Status, job.Stage, job.Message, job.Error,
		formatOptionalTime(job.StartedAt), formatOptionalTime(job.UpdatedAt), formatOptionalTime(job.CompletedAt))
	if err != nil {
		return DailyValidationJob{}, fmt.Errorf("save daily validation job: %w", err)
	}
	return s.GetDailyValidationJob(ctx, job.SummaryDate)
}

func (s *Store) GetDailyValidationJob(ctx context.Context, summaryDate string) (DailyValidationJob, error) {
	var job DailyValidationJob
	var startedAt, updatedAt, completedAt string
	err := s.db.QueryRowContext(ctx, `SELECT summary_date,verification_date,status,stage,message,error,started_at,updated_at,completed_at
		FROM review_daily_validation_jobs WHERE summary_date=?`, strings.TrimSpace(summaryDate)).Scan(
		&job.SummaryDate, &job.VerificationDate, &job.Status, &job.Stage, &job.Message, &job.Error, &startedAt, &updatedAt, &completedAt)
	if err != nil {
		return DailyValidationJob{}, err
	}
	job.StartedAt, _ = time.Parse(time.RFC3339, startedAt)
	job.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	job.CompletedAt, _ = time.Parse(time.RFC3339, completedAt)
	if _, resultErr := s.GetDailyValidation(ctx, job.SummaryDate); resultErr == nil {
		job.ResultAvailable = true
	}
	return job, nil
}

func (s *Store) SaveDailySummaryJob(ctx context.Context, job DailySummaryJob) (DailySummaryJob, error) {
	now := time.Now().UTC()
	if job.UpdatedAt.IsZero() {
		job.UpdatedAt = now
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO review_daily_summary_jobs (
		trade_date,window_start,window_end,freshness_rule,status,stage,completed_authors,total_authors,article_count,message,error,started_at,updated_at,completed_at
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(trade_date) DO UPDATE SET
		window_start=excluded.window_start, window_end=excluded.window_end, freshness_rule=excluded.freshness_rule,
		status=excluded.status, stage=excluded.stage, completed_authors=excluded.completed_authors,
		total_authors=excluded.total_authors, article_count=excluded.article_count, message=excluded.message,
		error=excluded.error, started_at=excluded.started_at, updated_at=excluded.updated_at, completed_at=excluded.completed_at`,
		job.TradeDate, formatOptionalTime(job.WindowStart), formatOptionalTime(job.WindowEnd), job.FreshnessRule,
		job.Status, job.Stage, job.CompletedAuthors, job.TotalAuthors, job.ArticleCount,
		job.Message, job.Error, formatOptionalTime(job.StartedAt), formatOptionalTime(job.UpdatedAt), formatOptionalTime(job.CompletedAt))
	if err != nil {
		return DailySummaryJob{}, fmt.Errorf("save daily summary job: %w", err)
	}
	return s.GetDailySummaryJob(ctx, job.TradeDate)
}

func (s *Store) GetDailySummaryJob(ctx context.Context, tradeDate string) (DailySummaryJob, error) {
	var job DailySummaryJob
	var windowStart, windowEnd, startedAt, updatedAt, completedAt string
	err := s.db.QueryRowContext(ctx, `SELECT trade_date,window_start,window_end,freshness_rule,status,stage,completed_authors,total_authors,article_count,message,error,started_at,updated_at,completed_at
		FROM review_daily_summary_jobs WHERE trade_date=?`, strings.TrimSpace(tradeDate)).Scan(
		&job.TradeDate, &windowStart, &windowEnd, &job.FreshnessRule, &job.Status, &job.Stage, &job.CompletedAuthors, &job.TotalAuthors, &job.ArticleCount,
		&job.Message, &job.Error, &startedAt, &updatedAt, &completedAt)
	if err != nil {
		return DailySummaryJob{}, err
	}
	job.WindowStart, _ = time.Parse(time.RFC3339, windowStart)
	job.WindowEnd, _ = time.Parse(time.RFC3339, windowEnd)
	job.StartedAt, _ = time.Parse(time.RFC3339, startedAt)
	job.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	job.CompletedAt, _ = time.Parse(time.RFC3339, completedAt)
	return job, nil
}

func (s *Store) ListAuthors(ctx context.Context, source string) ([]Author, error) {
	query := `SELECT author_id, source, author_name, COUNT(*), MAX(published_at) FROM review_posts`
	args := []any{}
	if strings.TrimSpace(source) != "" && source != "all" {
		query += ` WHERE source = ?`
		args = append(args, source)
	}
	query += ` GROUP BY author_id, source, CASE WHEN source='x' THEN '' ELSE author_name END ORDER BY MAX(published_at) DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list review authors: %w", err)
	}
	defer rows.Close()
	authors := []Author{}
	for rows.Next() {
		var author Author
		var latest string
		if err := rows.Scan(&author.ID, &author.Source, &author.Name, &author.PostCount, &latest); err != nil {
			return nil, err
		}
		author.LatestAt, _ = time.Parse(time.RFC3339, latest)
		authors = append(authors, author)
	}
	return authors, rows.Err()
}

const postSelect = `SELECT id, source, external_id, author_id, author_name, title, digest, content_text,
	cover_url, original_url, published_at, fetched_at, related_stocks, related_themes,
	read_status, favorite_status, ai_summary, ai_key_points, ai_outlook, ai_analyzed_at, ai_error FROM review_posts`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPost(row rowScanner) (Post, error) {
	var post Post
	var publishedAt, fetchedAt, stocks, themes, keyPoints, analyzedAt string
	var readStatus, favoriteStatus int
	err := row.Scan(&post.ID, &post.Source, &post.ExternalID, &post.AuthorID, &post.AuthorName,
		&post.Title, &post.Digest, &post.ContentText, &post.CoverURL, &post.OriginalURL,
		&publishedAt, &fetchedAt, &stocks, &themes, &readStatus, &favoriteStatus,
		&post.AISummary, &keyPoints, &post.AIOutlook, &analyzedAt, &post.AIError)
	if err != nil {
		return Post{}, err
	}
	post.PublishedAt, _ = time.Parse(time.RFC3339, publishedAt)
	post.FetchedAt, _ = time.Parse(time.RFC3339, fetchedAt)
	_ = json.Unmarshal([]byte(stocks), &post.RelatedStocks)
	_ = json.Unmarshal([]byte(themes), &post.RelatedThemes)
	_ = json.Unmarshal([]byte(keyPoints), &post.AIKeyPoints)
	if analyzedAt != "" {
		post.AIAnalyzedAt, _ = time.Parse(time.RFC3339, analyzedAt)
	}
	post.RelatedStocks = nonNilStrings(post.RelatedStocks)
	post.RelatedThemes = nonNilStrings(post.RelatedThemes)
	post.AIKeyPoints = nonNilStrings(post.AIKeyPoints)
	post.Read = readStatus != 0
	post.Favorite = favoriteStatus != 0
	return post, nil
}

func (s *Store) SaveAnalysis(ctx context.Context, id string, analysis llmAnalysis, analysisError string) (Post, error) {
	analyzedAt := ""
	if analysisError == "" {
		analyzedAt = time.Now().UTC().Format(time.RFC3339)
	}
	var stocks, themes any
	if analysis.RelatedStocks != nil {
		stocks = mustJSON(analysis.RelatedStocks)
	}
	if analysis.RelatedThemes != nil {
		themes = mustJSON(analysis.RelatedThemes)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE review_posts SET ai_summary=?, ai_key_points=?, ai_outlook=?, ai_analyzed_at=?, ai_error=?,
		related_stocks=COALESCE(?, related_stocks), related_themes=COALESCE(?, related_themes) WHERE id=?`,
		analysis.Summary, mustJSON(analysis.KeyPoints), analysis.Outlook, analyzedAt, analysisError, stocks, themes, id)
	if err != nil {
		return Post{}, fmt.Errorf("save review analysis: %w", err)
	}
	return s.GetPost(ctx, id)
}

func (s *Store) UpsertSubscription(ctx context.Context, sub Subscription) (Subscription, error) {
	if sub.ID == "" {
		sub.ID = stableID(sub.Source + "\n" + sub.HomepageURL)
	}
	if sub.CreatedAt.IsZero() {
		sub.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO review_subscriptions
		(id,source,name,homepage_url,external_id,config_id,enabled,last_sync_at,next_sync_at,last_status,last_error,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(source,homepage_url) DO UPDATE SET name=excluded.name, external_id=excluded.external_id, config_id=excluded.config_id, enabled=excluded.enabled`,
		sub.ID, sub.Source, sub.Name, sub.HomepageURL, sub.ExternalID, sub.ConfigID, boolInt(sub.Enabled), formatOptionalTime(sub.LastSyncAt), formatOptionalTime(sub.NextSyncAt), firstValue(sub.LastStatus, "pending"), sub.LastError, sub.CreatedAt.Format(time.RFC3339))
	if err != nil {
		return Subscription{}, fmt.Errorf("save subscription: %w", err)
	}
	return s.GetSubscriptionByURL(ctx, sub.Source, sub.HomepageURL)
}

func (s *Store) ListSubscriptions(ctx context.Context) ([]Subscription, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,source,name,homepage_url,external_id,config_id,enabled,last_sync_at,next_sync_at,last_status,last_error,created_at FROM review_subscriptions ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Subscription{}
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, sub)
	}
	return items, rows.Err()
}

func (s *Store) GetSubscription(ctx context.Context, id string) (Subscription, error) {
	return scanSubscription(s.db.QueryRowContext(ctx, `SELECT id,source,name,homepage_url,external_id,config_id,enabled,last_sync_at,next_sync_at,last_status,last_error,created_at FROM review_subscriptions WHERE id=?`, id))
}

func (s *Store) GetSubscriptionByURL(ctx context.Context, source, homepageURL string) (Subscription, error) {
	return scanSubscription(s.db.QueryRowContext(ctx, `SELECT id,source,name,homepage_url,external_id,config_id,enabled,last_sync_at,next_sync_at,last_status,last_error,created_at FROM review_subscriptions WHERE source=? AND homepage_url=?`, source, homepageURL))
}

func (s *Store) DeleteSubscription(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM review_subscriptions WHERE id=?`, id)
	return err
}

func (s *Store) SetSubscriptionSync(ctx context.Context, id, status, syncError string, next time.Time) error {
	// last_sync_at is the successful collection checkpoint, not the last attempt.
	// Advancing it on failure would discard the failed interval on the next sync.
	_, err := s.db.ExecContext(ctx, `UPDATE review_subscriptions SET last_sync_at=CASE WHEN ?='ok' THEN ? ELSE last_sync_at END,next_sync_at=?,last_status=?,last_error=? WHERE id=?`, status, time.Now().UTC().Format(time.RFC3339), next.UTC().Format(time.RFC3339), status, syncError, id)
	return err
}

func scanSubscription(row rowScanner) (Subscription, error) {
	var sub Subscription
	var enabled int
	var lastSync, nextSync, created string
	err := row.Scan(&sub.ID, &sub.Source, &sub.Name, &sub.HomepageURL, &sub.ExternalID, &sub.ConfigID, &enabled, &lastSync, &nextSync, &sub.LastStatus, &sub.LastError, &created)
	if err != nil {
		return Subscription{}, err
	}
	sub.Enabled = enabled != 0
	sub.LastSyncAt, _ = time.Parse(time.RFC3339, lastSync)
	sub.NextSyncAt, _ = time.Parse(time.RFC3339, nextSync)
	sub.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return sub, nil
}

func stableID(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:16])
}
func mustJSON(values []string) string {
	data, _ := json.Marshal(nonNilStrings(values))
	return string(data)
}
func formatOptionalTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
func firstValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
