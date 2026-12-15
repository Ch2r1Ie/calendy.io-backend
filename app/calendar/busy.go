package calendar

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/calendarapi"
)

type busyKey struct {
	userID int64
	from   int64
	to     int64
}

type busyEntry struct {
	spans   []app.Span
	expires time.Time
}

func (s *Service) Busy(ctx context.Context, userIDs []int64, from, to time.Time) ([]repo.Busy, error) {
	if !to.After(from) || to.Sub(from) > busyMaxRange || len(s.providers) == 0 {
		return []repo.Busy{}, nil
	}

	bucketFrom := from.UTC().Truncate(busyBucket)
	bucketTo := to.UTC().Truncate(busyBucket)
	if bucketTo.Before(to) {
		bucketTo = bucketTo.Add(busyBucket)
	}

	ids := slices.Clone(userIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)

	var (
		mu       sync.Mutex
		out      = make([]repo.Busy, 0)
		failures int
		strict   bool
		wg       sync.WaitGroup
		sem      = make(chan struct{}, busyWorkers)
	)
	add := func(userID int64, spans []app.Span) {
		for _, sp := range app.ClipSpans(spans, from, to) {
			out = append(out, repo.Busy{UserID: userID, StartAt: sp.Start, EndAt: sp.End})
		}
	}

	for _, userID := range ids {
		if userID <= 0 {
			continue
		}

		key := busyKey{userID: userID, from: bucketFrom.Unix(), to: bucketTo.Unix()}
		if cached, ok := s.cachedBusy(key); ok {
			mu.Lock()
			add(userID, cached)
			mu.Unlock()
			continue
		}

		wg.Add(1)
		sem <- struct{}{}

		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			spans, failed, err := s.userBusy(ctx, userID, bucketFrom, bucketTo)
			mu.Lock()
			defer mu.Unlock()

			if failed || err != nil {
				failures++

				if err != nil {
					slog.ErrorContext(ctx, "failed to look up the user's busy times from their calendars", app.ErrAttr(err), slog.Int64("user_id", userID))
				}
			}

			if err != nil {
				strict = true
				return
			}

			if !failed {
				s.cacheBusy(key, spans)
			}

			add(userID, spans)
		}()
	}

	wg.Wait()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if strict {
		return nil, &app.Err_Technical
	}

	if failures > 0 {
		slog.ErrorContext(ctx, "calendar busy lookup failed, users treated as free", slog.Int("failed", failures), slog.Int("users", len(ids)))
	}

	slices.SortFunc(out, func(a, b repo.Busy) int {
		if c := cmp.Compare(a.UserID, b.UserID); c != 0 {
			return c
		}

		return a.StartAt.Compare(b.StartAt)
	})
	return out, nil
}

func (s *Service) userBusy(ctx context.Context, userID int64, from, to time.Time) ([]app.Span, bool, error) {
	conns, err := s.repo.CalendarConnections(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the user's calendar connections for availability", app.ErrAttr(err), slog.Int64("user_id", userID))
		return nil, true, nil
	}

	var spans []app.Span
	failed := false

	for _, conn := range conns {
		p, ok := s.provider(conn.Provider)
		if !ok || conn.Status != repo.CalendarStatusOK {
			continue
		}

		got, err := s.connectionBusy(ctx, p, conn, from, to)
		if err != nil {
			if p.failClosed {
				return nil, true, err
			}

			failed = true
			continue
		}

		spans = append(spans, got...)
	}

	return app.MergeSpans(spans), failed, nil
}

func (s *Service) connectionBusy(ctx context.Context, p provider, conn repo.TblCalendarConnection, from, to time.Time) ([]app.Span, error) {
	cals, err := s.repo.ConnectedCalendars(ctx, conn.UserID, conn.ID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the connected calendars to read busy times", app.ErrAttr(err))

		return nil, err
	}

	ids := make([]string, 0, len(cals))

	for _, cal := range cals {
		if cal.CheckConflicts {
			ids = append(ids, cal.CalendarID)
		}
	}

	if len(ids) == 0 {
		return nil, nil
	}

	cctx, cancel := context.WithTimeout(ctx, busyCallTimeout)
	defer cancel()

	var spans []app.Span

	for start := from; start.Before(to); start = start.Add(busyChunk) {
		end := start.Add(busyChunk)
		if end.After(to) {
			end = to
		}

		err := s.withToken(cctx, p, conn, func(token string) error {
			got, err := p.client.FreeBusy(cctx, token, ids, start, end)
			if err != nil {
				return err
			}

			for _, iv := range got {
				spans = append(spans, app.Span{Start: iv.Start, End: iv.End})
			}

			return nil
		})

		if errors.Is(err, calendarapi.ErrUnauthorized) {
			s.markReconnect(ctx, conn)
		}

		if err != nil {
			return nil, err
		}
	}

	return spans, nil
}

func (s *Service) cachedBusy(key busyKey) ([]app.Span, bool) {
	s.busyMu.Lock()
	defer s.busyMu.Unlock()
	e, ok := s.busy[key]
	if !ok || !s.now().Before(e.expires) {
		return nil, false
	}

	return e.spans, true
}

func (s *Service) cacheBusy(key busyKey, spans []app.Span) {
	s.busyMu.Lock()
	defer s.busyMu.Unlock()
	now := s.now()

	if len(s.busy) >= busyCacheMax {
		for k, e := range s.busy {
			if !now.Before(e.expires) {
				delete(s.busy, k)
			}
		}

		if len(s.busy) >= busyCacheMax {
			clear(s.busy)
		}
	}

	s.busy[key] = busyEntry{spans: spans, expires: now.Add(busyCacheTTL)}
}

func (s *Service) forgetBusy(userID int64) {
	s.busyMu.Lock()
	defer s.busyMu.Unlock()

	for k := range s.busy {
		if k.userID == userID {
			delete(s.busy, k)
		}
	}
}

func (s *Service) BusyBlocks(ctx context.Context, userID int64, req BusyBlocksRequest) (BusyBlocksResponse, error) {
	from, fromErr := time.Parse(time.RFC3339, req.From)
	to, toErr := time.Parse(time.RFC3339, req.To)
	if fromErr != nil || toErr != nil || !to.After(from) || to.Sub(from) > blocksMaxRange {
		return BusyBlocksResponse{}, &app.Err_InvalidRequest
	}

	from, to = from.UTC(), to.UTC()

	conns, err := s.repo.CalendarConnections(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the user's calendar connections for busy blocks", app.ErrAttr(err), slog.Int64("user_id", userID))

		return BusyBlocksResponse{}, err
	}

	out := BusyBlocksResponse{Blocks: []BusyBlock{}}

	for _, conn := range conns {
		p, ok := s.provider(conn.Provider)
		if !ok || conn.Status != repo.CalendarStatusOK {
			continue
		}

		blocks, err := s.connectionBlocks(ctx, p, conn, from, to)
		if err != nil {
			out.Incomplete = true
			slog.ErrorContext(ctx, "failed to read busy blocks from a calendar connection", app.ErrAttr(err), slog.String("provider", conn.Provider), slog.Int64("user_id", conn.UserID), slog.Int64("connection_id", conn.ID))
			continue
		}

		out.Blocks = append(out.Blocks, blocks...)
	}

	slices.SortFunc(out.Blocks, func(a, b BusyBlock) int { return cmp.Compare(a.Start, b.Start) })
	return out, nil
}

func (s *Service) connectionBlocks(ctx context.Context, p provider, conn repo.TblCalendarConnection, from, to time.Time) ([]BusyBlock, error) {
	cals, err := s.repo.ConnectedCalendars(ctx, conn.UserID, conn.ID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the connected calendars to read busy blocks", app.ErrAttr(err))

		return nil, err
	}

	var blocks []BusyBlock

	for _, cal := range cals {
		if !cal.CheckConflicts {
			continue
		}

		spans, err := s.calendarBusy(ctx, p, conn, cal.CalendarID, from, to)
		if errors.Is(err, calendarapi.ErrUnauthorized) {
			s.markReconnect(ctx, conn)
		}

		if err != nil {
			return nil, err
		}

		for _, sp := range app.ClipSpans(spans, from, to) {
			block := BusyBlock{
				Start:    sp.Start.UTC().Format(time.RFC3339),
				End:      sp.End.UTC().Format(time.RFC3339),
				Calendar: cal.Name,
				Color:    cal.Color,
				Provider: conn.Provider,
			}

			blocks = append(blocks, block)
		}
	}

	return blocks, nil
}

func (s *Service) calendarBusy(ctx context.Context, p provider, conn repo.TblCalendarConnection, calendarID string, from, to time.Time) ([]app.Span, error) {
	cctx, cancel := context.WithTimeout(ctx, busyCallTimeout)
	defer cancel()

	ids := []string{calendarID}
	var spans []app.Span

	for start := from; start.Before(to); start = start.Add(busyChunk) {
		end := start.Add(busyChunk)
		if end.After(to) {
			end = to
		}

		err := s.withToken(cctx, p, conn, func(token string) error {
			got, err := p.client.FreeBusy(cctx, token, ids, start, end)
			if err != nil {
				return err
			}

			for _, iv := range got {
				spans = append(spans, app.Span{Start: iv.Start, End: iv.End})
			}

			return nil
		})

		if err != nil {
			return nil, err
		}
	}

	return app.MergeSpans(spans), nil
}
