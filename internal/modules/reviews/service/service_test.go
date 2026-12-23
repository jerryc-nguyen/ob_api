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
	nextRevID int64
	nextComID int64
	nextVotID int64
	reviews   map[int64]gen.Review
	comments  map[int64]gen.Comment
	votes     map[string]gen.Vote
}

func newMemRevQuerier() *memRevQuerier {
	return &memRevQuerier{
		nextRevID: 1,
		nextComID: 1,
		nextVotID: 1,
		reviews:   make(map[int64]gen.Review),
		comments:  make(map[int64]gen.Comment),
		votes:     make(map[string]gen.Vote),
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
	status := arg.Status
	if status == "" {
		status = "published"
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
		Status:          status,
		PublishedAt:     arg.PublishedAt,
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
	if arg.Status != nil {
		r.Status = *arg.Status
	}
	if arg.PublishedAt.Valid {
		r.PublishedAt = arg.PublishedAt
	}
	m.reviews[arg.ID] = r
	return r, nil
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

func TestCreateReview_DraftAllowsEmptyTitleAndZeroStars_NoRatingJob(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	ut := &fakeUploadTracker{}
	svc := newTestReviewService(q, ins, ut)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	doc := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Work in progress"}]}]}`)
	rev, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug:    "clean-code",
		Title:       "",
		ContentJSON: doc,
		VoteStar:    0,
		Status:      "draft",
	})
	require.NoError(t, err)
	require.Equal(t, "draft", rev.Review.Status)
	require.False(t, rev.Review.PublishedAt.Valid)
	require.Equal(t, "Work in progress", rev.Review.Content)
	require.Empty(t, ins.enqueued)
	require.Len(t, ut.calls, 1)
	require.Empty(t, ut.calls[0].uploadIDs)
}

func TestCreateReview_PublishedRequiresContentAndStar(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	svc := newTestReviewService(q, ins, nil)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	_, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Title only",
		Content:  "",
		VoteStar: 5,
		Status:   "published",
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
		Status:   "published",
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
		Title:    "Draft 1",
		Status:   "draft",
	})
	require.NoError(t, err)

	_, err = svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Draft 2",
		Status:   "draft",
	})
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindConflict, appErr.Kind)
}

func TestUpdateReview_DraftToPublishedSetsPublishedAtAndEnqueuesRatingAndSyncsUploads(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	ut := &fakeUploadTracker{}
	svc := newTestReviewService(q, ins, ut)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	draft, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Initial Draft",
		Status:   "draft",
	})
	require.NoError(t, err)
	require.Empty(t, ins.enqueued)

	doc := json.RawMessage(`{
		"type": "doc",
		"content": [
			{"type": "paragraph", "content": [{"type": "text", "text": "Finished review"}]},
			{"type": "image", "attrs": {"src": "https://cdn.example.com/a.jpg", "uploadId": 77}},
			{"type": "image", "attrs": {"src": "https://cdn.example.com/b.jpg", "uploadId": 88}}
		]
	}`)
	star := int32(5)
	pub := "published"
	html := "<p>Finished review</p>"
	updated, err := svc.UpdateReview(ctx, draft.Review.ID, service.UpdateReviewInput{
		ContentJSON: doc,
		ContentHTML: &html,
		VoteStar:    &star,
		Status:      &pub,
	})
	require.NoError(t, err)
	require.Equal(t, "published", updated.Review.Status)
	require.True(t, updated.Review.PublishedAt.Valid)
	require.Equal(t, "Finished review", updated.Review.Content)
	require.Len(t, ins.enqueued, 1)
	require.Len(t, ut.calls, 1)
	require.Equal(t, int64(1), ut.calls[0].userID)
	require.Equal(t, "Review", ut.calls[0].attachableType)
	require.Equal(t, draft.Review.ID, ut.calls[0].attachableID)
	require.Equal(t, []int64{77, 88}, ut.calls[0].uploadIDs)
}

func TestGetReview_DraftVisibleOnlyToOwner(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	svc := newTestReviewService(q, ins, nil)
	ownerCtx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
	otherCtx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})

	draft, err := svc.CreateReview(ownerCtx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "Secret Draft",
		Status:   "draft",
	})
	require.NoError(t, err)

	// Unauthenticated -> NotFound
	_, err = svc.GetReview(context.Background(), draft.Review.ID)
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindNotFound, appErr.Kind)

	// Different user -> NotFound
	_, err = svc.GetReview(otherCtx, draft.Review.ID)
	require.Error(t, err)
	appErr, ok = apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindNotFound, appErr.Kind)

	// Owner -> OK
	got, err := svc.GetReview(ownerCtx, draft.Review.ID)
	require.NoError(t, err)
	require.Equal(t, draft.Review.ID, got.Review.ID)
}

func TestGetMyReviewByBookSlug(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	svc := newTestReviewService(q, ins, nil)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	// None exists -> nil, nil
	res, err := svc.GetMyReviewByBookSlug(ctx, "clean-code")
	require.NoError(t, err)
	require.Nil(t, res)

	// Create draft -> returns draft
	draft, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug: "clean-code",
		Title:    "My Draft",
		Status:   "draft",
	})
	require.NoError(t, err)

	res, err = svc.GetMyReviewByBookSlug(ctx, "clean-code")
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, draft.Review.ID, res.Review.ID)
	require.Equal(t, "draft", res.Review.Status)

	// Unauthenticated -> Unauthorized
	_, err = svc.GetMyReviewByBookSlug(context.Background(), "clean-code")
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindUnauthorized, appErr.Kind)
}

func TestUpdateReview_RejectsPublishingEmptyPersistedContentJSON(t *testing.T) {
	q := newMemRevQuerier()
	ins := &fakeJobInserter{}
	svc := newTestReviewService(q, ins, nil)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	emptyDoc := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph"}]}`)
	draft, err := svc.CreateReview(ctx, service.CreateReviewInput{
		BookSlug:    "clean-code",
		Title:       "Empty Draft",
		ContentJSON: emptyDoc,
		Status:      "draft",
	})
	require.NoError(t, err)

	star := int32(5)
	pub := "published"
	_, err = svc.UpdateReview(ctx, draft.Review.ID, service.UpdateReviewInput{
		VoteStar: &star,
		Status:   &pub,
	})
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindValidation, appErr.Kind)
}
