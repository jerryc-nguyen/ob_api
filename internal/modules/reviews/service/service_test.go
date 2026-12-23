package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/service"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type fakeUploadSyncCall struct {
	userID         int64
	attachableType string
	attachableID   int64
	uploadIDs      []int64
}

type fakeUploadTracker struct {
	calls []fakeUploadSyncCall
	err   error
}

func (f *fakeUploadTracker) SyncAttachments(ctx context.Context, tx pgx.Tx, userID int64, attachableType string, attachableID int64, uploadIDs []int64) error {
	f.calls = append(f.calls, fakeUploadSyncCall{
		userID:         userID,
		attachableType: attachableType,
		attachableID:   attachableID,
		uploadIDs:      append([]int64(nil), uploadIDs...),
	})
	return f.err
}

type fakeTxMgr struct{}

func (f fakeTxMgr) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return fn(ctx, nil)
}

type fakeJobInserter struct {
	enqueued []river.JobArgs
}

func (f *fakeJobInserter) InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error {
	f.enqueued = append(f.enqueued, args)
	return nil
}

type fakeUserReader struct {
	users map[int64]contracts.UserSummary
}

func (f fakeUserReader) GetByID(ctx context.Context, id int64) (contracts.UserSummary, error) {
	u, ok := f.users[id]
	if !ok {
		return contracts.UserSummary{}, apperr.NotFound("not found", nil)
	}
	return u, nil
}
func (f fakeUserReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.UserSummary, error) {
	out := make(map[int64]contracts.UserSummary)
	for _, id := range ids {
		if u, ok := f.users[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}
func (f fakeUserReader) GetBySlug(ctx context.Context, slug string) (contracts.UserSummary, error) {
	for _, u := range f.users {
		if u.Slug == slug {
			return u, nil
		}
	}
	return contracts.UserSummary{}, apperr.NotFound("not found", nil)
}

type fakeBookReader struct {
	books map[int64]contracts.BookSummary
}

func (f fakeBookReader) GetBySlugOrID(ctx context.Context, slugOrID string) (contracts.BookSummary, error) {
	for _, b := range f.books {
		if b.Slug == slugOrID || b.ProductKey == slugOrID {
			return b, nil
		}
	}
	return contracts.BookSummary{}, apperr.NotFound("not found", nil)
}
func (f fakeBookReader) GetByProductKey(ctx context.Context, key string) (contracts.BookSummary, error) {
	return f.GetBySlugOrID(ctx, key)
}
func (f fakeBookReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.BookSummary, error) {
	out := make(map[int64]contracts.BookSummary)
	for _, id := range ids {
		if b, ok := f.books[id]; ok {
			out[id] = b
		}
	}
	return out, nil
}

type fakeColReader struct {
	exists bool
}

func (f fakeColReader) ListByBookID(ctx context.Context, bookID int64, limit int32) ([]contracts.CollectionSummary, error) {
	return nil, nil
}
func (f fakeColReader) ExistsCollectionBook(ctx context.Context, id int64) (bool, error) {
	return f.exists, nil
}

type memRevQuerier struct {
	nextRevID   int64
	nextDraftID int64
	nextComID   int64
	nextVotID   int64
	reviews     map[int64]gen.Review
	drafts      map[int64]gen.ArticleDraft
	comments    map[int64]gen.Comment
	votes       map[string]gen.Vote
}

func newMemRevQuerier() *memRevQuerier {
	return &memRevQuerier{
		nextRevID:   1,
		nextDraftID: 1,
		nextComID:   1,
		nextVotID:   1,
		reviews:     make(map[int64]gen.Review),
		drafts:      make(map[int64]gen.ArticleDraft),
		comments:    make(map[int64]gen.Comment),
		votes:       make(map[string]gen.Vote),
	}
}

func (m *memRevQuerier) ListReviewsLatest(ctx context.Context, arg gen.ListReviewsLatestParams) ([]gen.Review, error) {
	var out []gen.Review
	for _, r := range m.reviews {
		if !r.DeletedAt.Valid {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memRevQuerier) ListReviewsMostFavorited(ctx context.Context, arg gen.ListReviewsMostFavoritedParams) ([]gen.Review, error) {
	return m.ListReviewsLatest(ctx, gen.ListReviewsLatestParams{Limit: arg.Limit, Offset: arg.Offset})
}
func (m *memRevQuerier) CountReviews(ctx context.Context, arg gen.CountReviewsParams) (int64, error) {
	var c int64
	for _, r := range m.reviews {
		if !r.DeletedAt.Valid {
			c++
		}
	}
	return c, nil
}
func (m *memRevQuerier) GetActiveReviewByID(ctx context.Context, id int64) (gen.Review, error) {
	r, ok := m.reviews[id]
	if !ok || r.DeletedAt.Valid {
		return gen.Review{}, pgx.ErrNoRows
	}
	return r, nil
}
func (m *memRevQuerier) GetMyOriginReviewByBook(ctx context.Context, arg gen.GetMyOriginReviewByBookParams) (gen.Review, error) {
	for _, r := range m.reviews {
		if !r.DeletedAt.Valid && r.UserID == arg.UserID && r.BookID == arg.BookID && r.ConfirmedOrigin {
			return r, nil
		}
	}
	return gen.Review{}, pgx.ErrNoRows
}
func (m *memRevQuerier) CreateReview(ctx context.Context, arg gen.CreateReviewParams) (gen.Review, error) {
	if arg.ConfirmedOrigin {
		for _, existing := range m.reviews {
			if !existing.DeletedAt.Valid && existing.ConfirmedOrigin && existing.UserID == arg.UserID && existing.BookID == arg.BookID {
				return gen.Review{}, &pgconn.PgError{Code: "23505", ConstraintName: "uq_reviews_user_book_origin_active"}
			}
		}
	}
	id := m.nextRevID
	m.nextRevID++
	pubAt := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	if t, ok := arg.Column10.(time.Time); ok {
		pubAt = pgtype.Timestamptz{Time: t, Valid: true}
	}
	r := gen.Review{
		ID:              id,
		UserID:          arg.UserID,
		BookID:          arg.BookID,
		ProductKey:      arg.ProductKey,
		Title:           arg.Title,
		Content:         arg.Content,
		ContentHtml:     arg.ContentHtml,
		ContentJson:     arg.ContentJson,
		VoteStar:        arg.VoteStar,
		ConfirmedOrigin: arg.ConfirmedOrigin,
		PublishedAt:     pubAt,
		CreatedAt:       pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UpdatedAt:       pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}
	m.reviews[id] = r
	return r, nil
}
func (m *memRevQuerier) UpdateReview(ctx context.Context, arg gen.UpdateReviewParams) (gen.Review, error) {
	r, ok := m.reviews[arg.ID]
	if !ok || r.DeletedAt.Valid {
		return gen.Review{}, pgx.ErrNoRows
	}
	if arg.Title != nil {
		r.Title = *arg.Title
	}
	if arg.Content != nil {
		r.Content = *arg.Content
	}
	if arg.ContentHtml != nil {
		r.ContentHtml = *arg.ContentHtml
	}
	if arg.ContentJson != nil {
		r.ContentJson = arg.ContentJson
	}
	if arg.VoteStar != nil {
		r.VoteStar = *arg.VoteStar
	}
	m.reviews[arg.ID] = r
	return r, nil
}
func (m *memRevQuerier) GetArticleDraftByID(ctx context.Context, id int64) (gen.ArticleDraft, error) {
	d, ok := m.drafts[id]
	if !ok {
		return gen.ArticleDraft{}, pgx.ErrNoRows
	}
	return d, nil
}
func (m *memRevQuerier) GetReviewDraftByUserAndBook(ctx context.Context, arg gen.GetReviewDraftByUserAndBookParams) (gen.ArticleDraft, error) {
	for _, d := range m.drafts {
		if d.Kind == "review" && d.UserID == arg.UserID && d.BookID != nil && arg.BookID != nil && *d.BookID == *arg.BookID {
			return d, nil
		}
	}
	return gen.ArticleDraft{}, pgx.ErrNoRows
}
func (m *memRevQuerier) UpsertReviewDraft(ctx context.Context, arg gen.UpsertReviewDraftParams) (gen.ArticleDraft, error) {
	for id, existing := range m.drafts {
		if existing.Kind == "review" && existing.UserID == arg.UserID && existing.BookID != nil && arg.BookID != nil && *existing.BookID == *arg.BookID {
			if arg.ReviewID != nil {
				existing.ReviewID = arg.ReviewID
			}
			existing.Title = arg.Title
			existing.Content = arg.Content
			existing.ContentHtml = arg.ContentHtml
			existing.ContentJson = arg.ContentJson
			existing.VoteStar = arg.VoteStar
			existing.UpdatedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
			m.drafts[id] = existing
			return existing, nil
		}
	}
	id := m.nextDraftID
	m.nextDraftID++
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	d := gen.ArticleDraft{
		ID:          id,
		UserID:      arg.UserID,
		Kind:        "review",
		BookID:      arg.BookID,
		ReviewID:    arg.ReviewID,
		Title:       arg.Title,
		Content:     arg.Content,
		ContentHtml: arg.ContentHtml,
		ContentJson: arg.ContentJson,
		VoteStar:    arg.VoteStar,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.drafts[id] = d
	return d, nil
}
func (m *memRevQuerier) DeleteArticleDraftByID(ctx context.Context, arg gen.DeleteArticleDraftByIDParams) (int64, error) {
	d, ok := m.drafts[arg.ID]
	if !ok || d.UserID != arg.UserID {
		return 0, nil
	}
	delete(m.drafts, arg.ID)
	return 1, nil
}
func (m *memRevQuerier) DeleteReviewDraftByUserAndBook(ctx context.Context, arg gen.DeleteReviewDraftByUserAndBookParams) ([]int64, error) {
	var deleted []int64
	for id, d := range m.drafts {
		if d.Kind == "review" && d.UserID == arg.UserID && d.BookID != nil && arg.BookID != nil && *d.BookID == *arg.BookID {
			delete(m.drafts, id)
			deleted = append(deleted, id)
		}
	}
	return deleted, nil
}
func (m *memRevQuerier) SoftDeleteReview(ctx context.Context, id int64) (gen.Review, error) {
	r, ok := m.reviews[id]
	if !ok || r.DeletedAt.Valid {
		return gen.Review{}, pgx.ErrNoRows
	}
	r.DeletedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	m.reviews[id] = r
	return r, nil
}
func (m *memRevQuerier) SyncReviewCommentsCount(ctx context.Context, id int64) error {
	r, ok := m.reviews[id]
	if ok {
		var cnt int32
		for _, c := range m.comments {
			if c.CommentableType == "Post" && c.CommentableID == id {
				cnt++
			}
		}
		r.CommentsCount = cnt
		m.reviews[id] = r
	}
	return nil
}
func (m *memRevQuerier) UpdateReviewCachedVotesUp(ctx context.Context, arg gen.UpdateReviewCachedVotesUpParams) error {
	r, ok := m.reviews[arg.ID]
	if ok {
		r.CachedVotesUp = arg.CachedVotesUp
		m.reviews[arg.ID] = r
	}
	return nil
}
func (m *memRevQuerier) GetBookRatingStats(ctx context.Context, bookID int64) (gen.GetBookRatingStatsRow, error) {
	return gen.GetBookRatingStatsRow{}, nil
}
func (m *memRevQuerier) ListCommentsByReviewIDs(ctx context.Context, reviewIDs []int64) ([]gen.Comment, error) {
	var out []gen.Comment
	for _, c := range m.comments {
		out = append(out, c)
	}
	return out, nil
}
func (m *memRevQuerier) GetCommentByID(ctx context.Context, id int64) (gen.Comment, error) {
	c, ok := m.comments[id]
	if !ok {
		return gen.Comment{}, pgx.ErrNoRows
	}
	return c, nil
}
func (m *memRevQuerier) UpdateCommentCachedVotesUp(ctx context.Context, arg gen.UpdateCommentCachedVotesUpParams) error {
	return nil
}
func (m *memRevQuerier) GetVote(ctx context.Context, arg gen.GetVoteParams) (gen.Vote, error) {
	v, ok := m.votes[arg.TargetType]
	if !ok || v.TargetID != arg.TargetID || v.UserID != arg.UserID {
		return gen.Vote{}, pgx.ErrNoRows
	}
	return v, nil
}
func (m *memRevQuerier) CreateVote(ctx context.Context, arg gen.CreateVoteParams) (gen.Vote, error) {
	id := m.nextVotID
	m.nextVotID++
	v := gen.Vote{ID: id, UserID: arg.UserID, TargetType: arg.TargetType, TargetID: arg.TargetID}
	m.votes[arg.TargetType] = v
	return v, nil
}
func (m *memRevQuerier) DeleteVoteByID(ctx context.Context, id int64) error {
	for k, v := range m.votes {
		if v.ID == id {
			delete(m.votes, k)
		}
	}
	return nil
}
func (m *memRevQuerier) CountVotesByTarget(ctx context.Context, arg gen.CountVotesByTargetParams) (int32, error) {
	var cnt int32
	for _, v := range m.votes {
		if v.TargetType == arg.TargetType && v.TargetID == arg.TargetID {
			cnt++
		}
	}
	return cnt, nil
}

func TestUpsertReviewAndCommentsAndVoteToggle(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	ur := fakeUserReader{users: map[int64]contracts.UserSummary{1: {ID: 1, Name: "Alice", Slug: "alice"}}}
	br := fakeBookReader{books: map[int64]contracts.BookSummary{10: {ID: 10, Slug: "clean-code", ProductKey: "clean-code", Name: "Clean Code"}}}
	cr := fakeColReader{exists: true}

	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxMgr{}, ins, ur, br, cr)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	rev, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Awesome",
		Content:  "Great read",
		VoteStar: 5,
	})
	require.NoError(t, err)
	require.Equal(t, int64(10), rev.Review.BookID)
	require.Len(t, ins.enqueued, 1)

	// Seed a polymorphic comment on the review to verify Feeds hydration
	q.comments[1] = gen.Comment{
		ID:              1,
		CommentableType: "Post",
		CommentableID:   rev.Review.ID,
		UserID:          1,
		Comment:         "Nice!",
		CreatedAt:       pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}

	// Feeds returns hydrated review + comments
	items, _, err := svc.Feeds(context.Background(), service.FeedsInput{
		Sort:       "latest",
		Pagination: httpkit.Pagination{Page: 1, PerPage: 20},
	})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Len(t, items[0].Comments, 1)

	// Vote on ProductCollection enqueues CollectionBookVoteChangedArgs
	vRes, err := svc.ToggleVote(ctx, "ProductCollection", 55)
	require.NoError(t, err)
	require.True(t, vRes.Voted)
	require.Equal(t, int32(1), vRes.VotesCount)
	require.Len(t, ins.enqueued, 2)
}

func newTestReviewService(q *memRevQuerier, ins *fakeJobInserter, ut *fakeUploadTracker) *service.Service {
	ur := fakeUserReader{users: map[int64]contracts.UserSummary{
		1: {ID: 1, Name: "Alice", Slug: "alice"},
		2: {ID: 2, Name: "Bob", Slug: "bob"},
	}}
	br := fakeBookReader{books: map[int64]contracts.BookSummary{
		10: {ID: 10, Slug: "clean-code", ProductKey: "clean-code", Name: "Clean Code"},
	}}
	cr := fakeColReader{exists: true}
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxMgr{}, ins, ur, br, cr)
	if ut != nil {
		svc.SetUploadTracker(ut)
	}
	return svc
}

func TestUpsertReviewDraft_AllowsEmptyAndZeroStarsAndSyncsUploads(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	ut := &fakeUploadTracker{}
	svc := newTestReviewService(q, ins, ut)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	doc := json.RawMessage(`{
		"type": "doc",
		"content": [
			{"type": "paragraph", "content": [{"type": "text", "text": "Work in progress"}]},
			{"type": "image", "attrs": {"src": "https://cdn.example.com/a.jpg", "uploadId": 55}}
		]
	}`)
	draft, err := svc.UpsertReviewDraft(ctx, "clean-code", service.UpsertDraftInput{
		Title:       "",
		ContentJSON: doc,
		VoteStar:    0,
	})
	require.NoError(t, err)
	require.Equal(t, "review", draft.Kind)
	require.Equal(t, "Work in progress", draft.Content)
	require.Equal(t, int32(0), draft.VoteStar)
	require.Empty(t, ins.enqueued)
	require.Len(t, ut.calls, 1)
	require.Equal(t, "ArticleDraft", ut.calls[0].attachableType)
	require.Equal(t, draft.ID, ut.calls[0].attachableID)
	require.Equal(t, []int64{55}, ut.calls[0].uploadIDs)

	// Upsert again updates the same draft
	draft2, err := svc.UpsertReviewDraft(ctx, "clean-code", service.UpsertDraftInput{
		Title:    "Updated Title",
		Content:  "",
		VoteStar: 3,
	})
	require.NoError(t, err)
	require.Equal(t, draft.ID, draft2.ID)
	require.Equal(t, "Updated Title", draft2.Title)
	require.Equal(t, int32(3), draft2.VoteStar)
	require.Len(t, ut.calls, 2)
	require.Empty(t, ut.calls[1].uploadIDs)
}

func TestCreateReview_RequiresContentAndStar(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	svc := newTestReviewService(q, ins, nil)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	_, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Title only",
		Content:  "",
		VoteStar: 5,
	})
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindValidation, appErr.Kind)

	_, err = svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Title",
		Content:  "Some content",
		VoteStar: 0,
	})
	require.Error(t, err)
	appErr, ok = apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindValidation, appErr.Kind)
}

func TestCreateReview_DuplicateActiveOriginReturnsConflict(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	svc := newTestReviewService(q, ins, nil)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	_, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Review 1",
		Content:  "Content 1",
		VoteStar: 5,
	})
	require.NoError(t, err)

	_, err = svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Review 2",
		Content:  "Content 2",
		VoteStar: 4,
	})
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindConflict, appErr.Kind)
}

func TestCreateReview_DeletesDraftAndTransfersImageAttachments(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	ut := &fakeUploadTracker{}
	svc := newTestReviewService(q, ins, ut)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	draftDoc := json.RawMessage(`{
		"type": "doc",
		"content": [
			{"type": "paragraph", "content": [{"type": "text", "text": "Draft text"}]},
			{"type": "image", "attrs": {"src": "https://cdn.example.com/a.jpg", "uploadId": 77}}
		]
	}`)
	draft, err := svc.UpsertReviewDraft(ctx, "clean-code", service.UpsertDraftInput{
		Title:       "Draft",
		ContentJSON: draftDoc,
		VoteStar:    0,
	})
	require.NoError(t, err)
	ut.calls = nil

	pubDoc := json.RawMessage(`{
		"type": "doc",
		"content": [
			{"type": "paragraph", "content": [{"type": "text", "text": "Finished review"}]},
			{"type": "image", "attrs": {"src": "https://cdn.example.com/a.jpg", "uploadId": 77}},
			{"type": "image", "attrs": {"src": "https://cdn.example.com/b.jpg", "uploadId": 88}}
		]
	}`)
	rev, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug:    "clean-code",
		Title:       "Finished",
		ContentJSON: pubDoc,
		ContentHTML: "<p>Finished review</p>",
		VoteStar:    5,
	})
	require.NoError(t, err)
	require.True(t, rev.Review.PublishedAt.Valid)
	require.Equal(t, "Finished review", rev.Review.Content)
	require.Len(t, ins.enqueued, 1)

	// Draft should be deleted
	_, err = q.GetArticleDraftByID(ctx, draft.ID)
	require.ErrorIs(t, err, pgx.ErrNoRows)

	// ArticleDraft detached BEFORE Review attached
	require.Len(t, ut.calls, 2)
	require.Equal(t, "ArticleDraft", ut.calls[0].attachableType)
	require.Equal(t, draft.ID, ut.calls[0].attachableID)
	require.Empty(t, ut.calls[0].uploadIDs)

	require.Equal(t, "Review", ut.calls[1].attachableType)
	require.Equal(t, rev.Review.ID, ut.calls[1].attachableID)
	require.Equal(t, []int64{77, 88}, ut.calls[1].uploadIDs)
}

func TestUpdateReview_DeletesDraftAndTransfersImageAttachments(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	ut := &fakeUploadTracker{}
	svc := newTestReviewService(q, ins, ut)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	rev, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Initial",
		Content:  "Initial content",
		VoteStar: 4,
	})
	require.NoError(t, err)

	draft, err := svc.UpsertReviewDraft(ctx, "clean-code", service.UpsertDraftInput{
		ReviewID: &rev.Review.ID,
		Title:    "Edit in progress",
		Content:  "Updated draft",
		VoteStar: 5,
	})
	require.NoError(t, err)
	ut.calls = nil
	ins.enqueued = nil

	pubDoc := json.RawMessage(`{
		"type": "doc",
		"content": [
			{"type": "paragraph", "content": [{"type": "text", "text": "Updated final"}]},
			{"type": "image", "attrs": {"src": "https://cdn.example.com/c.jpg", "uploadId": 99}}
		]
	}`)
	star := int32(5)
	updated, err := svc.UpdateReview(ctx, rev.Review.ID, service.UpdateReviewInput{
		ContentJSON: pubDoc,
		VoteStar:    &star,
	})
	require.NoError(t, err)
	require.Equal(t, "Updated final", updated.Review.Content)
	require.Len(t, ins.enqueued, 1)

	_, err = q.GetArticleDraftByID(ctx, draft.ID)
	require.ErrorIs(t, err, pgx.ErrNoRows)

	require.Len(t, ut.calls, 2)
	require.Equal(t, "ArticleDraft", ut.calls[0].attachableType)
	require.Equal(t, draft.ID, ut.calls[0].attachableID)
	require.Empty(t, ut.calls[0].uploadIDs)
	require.Equal(t, "Review", ut.calls[1].attachableType)
	require.Equal(t, rev.Review.ID, ut.calls[1].attachableID)
	require.Equal(t, []int64{99}, ut.calls[1].uploadIDs)
}

func TestGetMyBookReview_ReturnsBothReviewAndDraft(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	svc := newTestReviewService(q, ins, nil)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	// Neither exists
	res, err := svc.GetMyBookReview(ctx, "clean-code")
	require.NoError(t, err)
	require.Nil(t, res.Review)
	require.Nil(t, res.Draft)

	// Create published review
	rev, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Published",
		Content:  "Great",
		VoteStar: 5,
	})
	require.NoError(t, err)

	// Save edit draft
	draft, err := svc.UpsertReviewDraft(ctx, "clean-code", service.UpsertDraftInput{
		ReviewID: &rev.Review.ID,
		Title:    "Edit Draft",
		Content:  "Draft body",
		VoteStar: 4,
	})
	require.NoError(t, err)

	res, err = svc.GetMyBookReview(ctx, "clean-code")
	require.NoError(t, err)
	require.NotNil(t, res.Review)
	require.Equal(t, rev.Review.ID, res.Review.Review.ID)
	require.NotNil(t, res.Draft)
	require.Equal(t, draft.ID, res.Draft.ID)

	// Unauthenticated -> Unauthorized
	_, err = svc.GetMyBookReview(context.Background(), "clean-code")
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindUnauthorized, appErr.Kind)
}

func TestDeleteDraft_VerifiesOwnershipAndOrphansImages(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	ut := &fakeUploadTracker{}
	svc := newTestReviewService(q, ins, ut)
	ownerCtx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
	otherCtx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})

	draft, err := svc.UpsertReviewDraft(ownerCtx, "clean-code", service.UpsertDraftInput{
		Title: "Owner Draft",
	})
	require.NoError(t, err)
	ut.calls = nil

	// Other user -> Forbidden
	err = svc.DeleteDraft(otherCtx, draft.ID)
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindForbidden, appErr.Kind)

	// Owner -> OK, orphans images and deletes draft
	err = svc.DeleteDraft(ownerCtx, draft.ID)
	require.NoError(t, err)
	require.Len(t, ut.calls, 1)
	require.Equal(t, "ArticleDraft", ut.calls[0].attachableType)
	require.Equal(t, draft.ID, ut.calls[0].attachableID)
	require.Empty(t, ut.calls[0].uploadIDs)

	_, err = q.GetArticleDraftByID(ownerCtx, draft.ID)
	require.ErrorIs(t, err, pgx.ErrNoRows)

	// Deleting again -> NotFound
	err = svc.DeleteDraft(ownerCtx, draft.ID)
	require.Error(t, err)
	appErr, ok = apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindNotFound, appErr.Kind)
}
