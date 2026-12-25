package service_test

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/tags/service"
	"ob_v2/api/internal/modules/tags/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type fakeTxMgr struct{}

func (f fakeTxMgr) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return fn(ctx, nil)
}

type fakeUserReader struct {
	users map[int64]contracts.UserSummary
}

func (f fakeUserReader) GetByID(ctx context.Context, id int64) (contracts.UserSummary, error) {
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return contracts.UserSummary{}, apperr.NotFound("not found", nil)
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
		if b.Slug == slugOrID || (slugOrID == "10" && b.ID == 10) || (slugOrID == "11" && b.ID == 11) {
			return b, nil
		}
	}
	return contracts.BookSummary{}, apperr.NotFound("not found", nil)
}
func (f fakeBookReader) GetByProductKey(ctx context.Context, key string) (contracts.BookSummary, error) {
	return contracts.BookSummary{}, apperr.NotFound("not found", nil)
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

type memTagQuerier struct {
	nextTagID     int64
	nextUserTagID int64
	nextTaggingID int64
	tags          map[int64]gen.Tag
	userTags      map[int64]gen.UserTag
	taggings      map[int64]gen.Tagging
}

func newMemTagQuerier() *memTagQuerier {
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	return &memTagQuerier{
		nextTagID:     3,
		nextUserTagID: 1,
		nextTaggingID: 1,
		tags: map[int64]gen.Tag{
			1: {ID: 1, Name: "Đã đọc", Slug: "da-doc", TagType: "shelf", IsDefault: true, CreatedAt: now, UpdatedAt: now},
			2: {ID: 2, Name: "Yêu thích", Slug: "yeu-thich", TagType: "shelf", IsDefault: true, CreatedAt: now, UpdatedAt: now},
		},
		userTags: make(map[int64]gen.UserTag),
		taggings: make(map[int64]gen.Tagging),
	}
}

func (m *memTagQuerier) ListDefaultTags(ctx context.Context) ([]gen.Tag, error) {
	var out []gen.Tag
	for _, t := range m.tags {
		if t.IsDefault {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *memTagQuerier) UpsertTag(ctx context.Context, arg gen.UpsertTagParams) (gen.Tag, error) {
	for _, t := range m.tags {
		if t.Slug == arg.Slug && t.TagType == arg.TagType {
			return t, nil
		}
	}
	id := m.nextTagID
	m.nextTagID++
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	t := gen.Tag{ID: id, Name: arg.Name, Slug: arg.Slug, TagType: arg.TagType, IsDefault: false, CreatedAt: now, UpdatedAt: now}
	m.tags[id] = t
	return t, nil
}

func (m *memTagQuerier) GetTagBySlugAndType(ctx context.Context, arg gen.GetTagBySlugAndTypeParams) (gen.Tag, error) {
	for _, t := range m.tags {
		if t.Slug == arg.Slug && t.TagType == arg.TagType {
			return t, nil
		}
	}
	return gen.Tag{}, pgx.ErrNoRows
}

func (m *memTagQuerier) GetTagBySlug(ctx context.Context, slug string) (gen.Tag, error) {
	for _, t := range m.tags {
		if t.Slug == slug {
			return t, nil
		}
	}
	return gen.Tag{}, pgx.ErrNoRows
}

func (m *memTagQuerier) GetDefaultTagBySlug(ctx context.Context, slug string) (gen.Tag, error) {
	for _, t := range m.tags {
		if t.Slug == slug && t.IsDefault {
			return t, nil
		}
	}
	return gen.Tag{}, pgx.ErrNoRows
}

func (m *memTagQuerier) SyncTagTaggingsCount(ctx context.Context, id int64) (gen.Tag, error) {
	t, ok := m.tags[id]
	if !ok {
		return gen.Tag{}, pgx.ErrNoRows
	}
	var cnt int32
	for _, tg := range m.taggings {
		if tg.TagID == id {
			cnt++
		}
	}
	t.TaggingsCount = cnt
	m.tags[id] = t
	return t, nil
}

func (m *memTagQuerier) UpsertUserTag(ctx context.Context, arg gen.UpsertUserTagParams) (gen.UserTag, error) {
	for _, ut := range m.userTags {
		if ut.UserID == arg.UserID && ut.TagID == arg.TagID {
			return ut, nil
		}
	}
	return m.CreateUserTag(ctx, gen.CreateUserTagParams(arg))
}

func (m *memTagQuerier) CreateUserTag(ctx context.Context, arg gen.CreateUserTagParams) (gen.UserTag, error) {
	for _, ut := range m.userTags {
		if ut.UserID == arg.UserID && ut.TagID == arg.TagID {
			return gen.UserTag{}, &pgconn.PgError{Code: "23505"}
		}
	}
	id := m.nextUserTagID
	m.nextUserTagID++
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	vis := arg.Visibility
	if vis == "" {
		vis = "public"
	}
	ut := gen.UserTag{
		ID:          id,
		UserID:      arg.UserID,
		TagID:       arg.TagID,
		Visibility:  vis,
		Description: arg.Description,
		BannerUrl:   arg.BannerUrl,
		LastUsedAt:  now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.userTags[id] = ut
	return ut, nil
}

func (m *memTagQuerier) GetUserTagByUserAndSlug(ctx context.Context, arg gen.GetUserTagByUserAndSlugParams) (gen.GetUserTagByUserAndSlugRow, error) {
	for _, ut := range m.userTags {
		t := m.tags[ut.TagID]
		if ut.UserID == arg.UserID && t.Slug == arg.Slug {
			return gen.GetUserTagByUserAndSlugRow{
				ID: ut.ID, UserID: ut.UserID, TagID: ut.TagID, Visibility: ut.Visibility,
				Description: ut.Description, BannerUrl: ut.BannerUrl, CoverImageUrl: ut.CoverImageUrl,
				BooksCount: ut.BooksCount, LastUsedAt: ut.LastUsedAt, CreatedAt: ut.CreatedAt, UpdatedAt: ut.UpdatedAt,
				Name: t.Name, Slug: t.Slug, TagType: t.TagType, IsDefault: t.IsDefault,
			}, nil
		}
	}
	return gen.GetUserTagByUserAndSlugRow{}, pgx.ErrNoRows
}

func (m *memTagQuerier) GetPublicUserTagBySlug(ctx context.Context, slug string) (gen.GetPublicUserTagBySlugRow, error) {
	for _, ut := range m.userTags {
		t := m.tags[ut.TagID]
		if t.Slug == slug && ut.Visibility == "public" {
			return gen.GetPublicUserTagBySlugRow{
				ID: ut.ID, UserID: ut.UserID, TagID: ut.TagID, Visibility: ut.Visibility,
				Description: ut.Description, BannerUrl: ut.BannerUrl, CoverImageUrl: ut.CoverImageUrl,
				BooksCount: ut.BooksCount, LastUsedAt: ut.LastUsedAt, CreatedAt: ut.CreatedAt, UpdatedAt: ut.UpdatedAt,
				Name: t.Name, Slug: t.Slug, TagType: t.TagType, IsDefault: t.IsDefault,
			}, nil
		}
	}
	return gen.GetPublicUserTagBySlugRow{}, pgx.ErrNoRows
}

func (m *memTagQuerier) ListUserTagsByUserID(ctx context.Context, arg gen.ListUserTagsByUserIDParams) ([]gen.ListUserTagsByUserIDRow, error) {
	var out []gen.ListUserTagsByUserIDRow
	for _, ut := range m.userTags {
		t := m.tags[ut.TagID]
		if ut.UserID != arg.UserID {
			continue
		}
		if !arg.IncludePrivate && ut.Visibility != "public" {
			continue
		}
		if arg.TagType != "" && t.TagType != arg.TagType {
			continue
		}
		out = append(out, gen.ListUserTagsByUserIDRow{
			ID: ut.ID, UserID: ut.UserID, TagID: ut.TagID, Visibility: ut.Visibility,
			Description: ut.Description, BannerUrl: ut.BannerUrl, CoverImageUrl: ut.CoverImageUrl,
			BooksCount: ut.BooksCount, LastUsedAt: ut.LastUsedAt, CreatedAt: ut.CreatedAt, UpdatedAt: ut.UpdatedAt,
			Name: t.Name, Slug: t.Slug, TagType: t.TagType, IsDefault: t.IsDefault,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (m *memTagQuerier) CountUserTagsByUserID(ctx context.Context, arg gen.CountUserTagsByUserIDParams) (int64, error) {
	rows, _ := m.ListUserTagsByUserID(ctx, gen.ListUserTagsByUserIDParams{
		UserID: arg.UserID, IncludePrivate: arg.IncludePrivate, TagType: arg.TagType,
	})
	return int64(len(rows)), nil
}

func (m *memTagQuerier) ListUserTagsForModal(ctx context.Context, userID int64) ([]gen.ListUserTagsForModalRow, error) {
	var out []gen.ListUserTagsForModalRow
	for _, ut := range m.userTags {
		if ut.UserID != userID {
			continue
		}
		t := m.tags[ut.TagID]
		out = append(out, gen.ListUserTagsForModalRow{
			ID: ut.ID, UserID: ut.UserID, TagID: ut.TagID, Visibility: ut.Visibility,
			Description: ut.Description, BannerUrl: ut.BannerUrl, CoverImageUrl: ut.CoverImageUrl,
			BooksCount: ut.BooksCount, LastUsedAt: ut.LastUsedAt, CreatedAt: ut.CreatedAt, UpdatedAt: ut.UpdatedAt,
			Name: t.Name, Slug: t.Slug, TagType: t.TagType, IsDefault: t.IsDefault,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].LastUsedAt.Time.Equal(out[j].LastUsedAt.Time) {
			return out[i].LastUsedAt.Time.After(out[j].LastUsedAt.Time)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (m *memTagQuerier) ListPublicUserTags(ctx context.Context, arg gen.ListPublicUserTagsParams) ([]gen.ListPublicUserTagsRow, error) {
	var out []gen.ListPublicUserTagsRow
	for _, ut := range m.userTags {
		t := m.tags[ut.TagID]
		if ut.Visibility == "public" && ut.BooksCount > 0 && !t.IsDefault && (arg.TagType == "" || t.TagType == arg.TagType) {
			out = append(out, gen.ListPublicUserTagsRow{
				ID: ut.ID, UserID: ut.UserID, TagID: ut.TagID, Visibility: ut.Visibility,
				Description: ut.Description, BannerUrl: ut.BannerUrl, CoverImageUrl: ut.CoverImageUrl,
				BooksCount: ut.BooksCount, LastUsedAt: ut.LastUsedAt, CreatedAt: ut.CreatedAt, UpdatedAt: ut.UpdatedAt,
				Name: t.Name, Slug: t.Slug, TagType: t.TagType, IsDefault: t.IsDefault,
			})
		}
	}
	return out, nil
}

func (m *memTagQuerier) CountPublicUserTags(ctx context.Context, tagType string) (int64, error) {
	rows, _ := m.ListPublicUserTags(ctx, gen.ListPublicUserTagsParams{TagType: tagType})
	return int64(len(rows)), nil
}

func (m *memTagQuerier) UpdateUserTagMetadata(ctx context.Context, arg gen.UpdateUserTagMetadataParams) (gen.UserTag, error) {
	for id, ut := range m.userTags {
		if ut.UserID == arg.UserID && ut.TagID == arg.TagID {
			if arg.Visibility != nil {
				ut.Visibility = *arg.Visibility
			}
			if arg.Description != nil {
				ut.Description = *arg.Description
			}
			if arg.BannerUrl != nil {
				ut.BannerUrl = *arg.BannerUrl
			}
			m.userTags[id] = ut
			return ut, nil
		}
	}
	return gen.UserTag{}, pgx.ErrNoRows
}

func (m *memTagQuerier) SyncUserTagStats(ctx context.Context, arg gen.SyncUserTagStatsParams) (gen.UserTag, error) {
	if arg.UserTagID == nil {
		return gen.UserTag{}, pgx.ErrNoRows
	}
	ut, ok := m.userTags[*arg.UserTagID]
	if !ok {
		return gen.UserTag{}, pgx.ErrNoRows
	}
	var cnt int32
	for _, tg := range m.taggings {
		if tg.UserTagID != nil && *tg.UserTagID == *arg.UserTagID && tg.TaggableType == "book" {
			cnt++
		}
	}
	ut.BooksCount = cnt
	ut.CoverImageUrl = arg.CoverImageUrl
	if arg.TouchLastUsed {
		ut.LastUsedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	}
	m.userTags[*arg.UserTagID] = ut
	return ut, nil
}

func (m *memTagQuerier) ListPublicUserTagsByBookID(ctx context.Context, arg gen.ListPublicUserTagsByBookIDParams) ([]gen.ListPublicUserTagsByBookIDRow, error) {
	var out []gen.ListPublicUserTagsByBookIDRow
	seen := make(map[int64]bool)
	for _, tg := range m.taggings {
		if tg.TaggableType != "book" || tg.TaggableID != arg.TaggableID || tg.UserTagID == nil {
			continue
		}
		ut := m.userTags[*tg.UserTagID]
		t := m.tags[ut.TagID]
		if ut.Visibility == "public" && !t.IsDefault && !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, gen.ListPublicUserTagsByBookIDRow{
				ID: t.ID, Name: t.Name, Slug: t.Slug, BooksCount: t.TaggingsCount,
			})
		}
	}
	return out, nil
}

func (m *memTagQuerier) GetTagging(ctx context.Context, arg gen.GetTaggingParams) (gen.Tagging, error) {
	for _, tg := range m.taggings {
		if tg.TagID == arg.TagID && tg.TaggableType == arg.TaggableType && tg.TaggableID == arg.TaggableID &&
			tg.TaggerID != nil && arg.TaggerID != nil && *tg.TaggerID == *arg.TaggerID && tg.Context == arg.Context {
			return tg, nil
		}
	}
	return gen.Tagging{}, pgx.ErrNoRows
}

func (m *memTagQuerier) GetTaggingByID(ctx context.Context, id int64) (gen.Tagging, error) {
	if tg, ok := m.taggings[id]; ok {
		return tg, nil
	}
	return gen.Tagging{}, pgx.ErrNoRows
}

func (m *memTagQuerier) CreateTagging(ctx context.Context, arg gen.CreateTaggingParams) (gen.Tagging, error) {
	id := m.nextTaggingID
	m.nextTaggingID++
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	tg := gen.Tagging{
		ID: id, TagID: arg.TagID, UserTagID: arg.UserTagID, TaggableType: arg.TaggableType,
		TaggableID: arg.TaggableID, TaggerID: arg.TaggerID, Context: arg.Context, CreatedAt: now, UpdatedAt: now,
	}
	m.taggings[id] = tg
	return tg, nil
}

func (m *memTagQuerier) DeleteTaggingByID(ctx context.Context, id int64) error {
	delete(m.taggings, id)
	return nil
}

func (m *memTagQuerier) ListTaggingsByUserTag(ctx context.Context, arg gen.ListTaggingsByUserTagParams) ([]gen.Tagging, error) {
	var out []gen.Tagging
	for _, tg := range m.taggings {
		if tg.UserTagID != nil && arg.UserTagID != nil && *tg.UserTagID == *arg.UserTagID {
			out = append(out, tg)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortValue1 != out[j].SortValue1 {
			return out[i].SortValue1 > out[j].SortValue1
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (m *memTagQuerier) CountTaggingsByUserTag(ctx context.Context, userTagID *int64) (int64, error) {
	var cnt int64
	for _, tg := range m.taggings {
		if tg.UserTagID != nil && userTagID != nil && *tg.UserTagID == *userTagID {
			cnt++
		}
	}
	return cnt, nil
}

func (m *memTagQuerier) ListTagIDsByTaggerAndItem(ctx context.Context, arg gen.ListTagIDsByTaggerAndItemParams) ([]int64, error) {
	var out []int64
	for _, tg := range m.taggings {
		if tg.TaggerID != nil && arg.TaggerID != nil && *tg.TaggerID == *arg.TaggerID &&
			tg.TaggableType == arg.TaggableType && tg.TaggableID == arg.TaggableID {
			out = append(out, tg.TagID)
		}
	}
	return out, nil
}

func (m *memTagQuerier) ListBookTaggingsByTagger(ctx context.Context, arg gen.ListBookTaggingsByTaggerParams) ([]gen.ListBookTaggingsByTaggerRow, error) {
	var out []gen.ListBookTaggingsByTaggerRow
	for _, tg := range m.taggings {
		if tg.TaggerID != nil && arg.TaggerID != nil && *tg.TaggerID == *arg.TaggerID &&
			tg.TaggableType == "book" && tg.TaggableID == arg.TaggableID {
			out = append(out, gen.ListBookTaggingsByTaggerRow{
				ID:        tg.ID,
				TagID:     tg.TagID,
				UserTagID: tg.UserTagID,
			})
		}
	}
	return out, nil
}

func (m *memTagQuerier) GetLatestBookIDByUserTag(ctx context.Context, userTagID *int64) (int64, error) {
	var latest *gen.Tagging
	for _, tg := range m.taggings {
		if tg.UserTagID != nil && userTagID != nil && *tg.UserTagID == *userTagID && tg.TaggableType == "book" {
			tgCopy := tg
			if latest == nil || tgCopy.ID > latest.ID {
				latest = &tgCopy
			}
		}
	}
	if latest == nil {
		return 0, pgx.ErrNoRows
	}
	return latest.TaggableID, nil
}

func (m *memTagQuerier) UpdateTaggingSortValue1(ctx context.Context, arg gen.UpdateTaggingSortValue1Params) error {
	if tg, ok := m.taggings[arg.ID]; ok {
		tg.SortValue1 = arg.SortValue1
		m.taggings[arg.ID] = tg
	}
	return nil
}

func (m *memTagQuerier) CountDistinctBooksByTagSlug(ctx context.Context, slug string) (int64, error) {
	seen := make(map[int64]bool)
	for _, tg := range m.taggings {
		t := m.tags[tg.TagID]
		if t.Slug != slug || tg.TaggableType != "book" {
			continue
		}
		if tg.UserTagID != nil && m.userTags[*tg.UserTagID].Visibility != "public" {
			continue
		}
		seen[tg.TaggableID] = true
	}
	return int64(len(seen)), nil
}

func (m *memTagQuerier) ListDistinctBooksByTagSlug(ctx context.Context, arg gen.ListDistinctBooksByTagSlugParams) ([]gen.ListDistinctBooksByTagSlugRow, error) {
	byBook := make(map[int64]gen.ListDistinctBooksByTagSlugRow)
	for _, tg := range m.taggings {
		t := m.tags[tg.TagID]
		if t.Slug != arg.Slug || tg.TaggableType != "book" {
			continue
		}
		if tg.UserTagID != nil && m.userTags[*tg.UserTagID].Visibility != "public" {
			continue
		}
		cur, exists := byBook[tg.TaggableID]
		if !exists || tg.SortValue1 > cur.SortValue1 || (tg.SortValue1 == cur.SortValue1 && tg.ID > cur.ID) {
			byBook[tg.TaggableID] = gen.ListDistinctBooksByTagSlugRow{
				ID:         tg.ID,
				TaggableID: tg.TaggableID,
				SortValue1: tg.SortValue1,
			}
		}
	}
	out := make([]gen.ListDistinctBooksByTagSlugRow, 0, len(byBook))
	for _, row := range byBook {
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortValue1 != out[j].SortValue1 {
			return out[i].SortValue1 > out[j].SortValue1
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func newTestService(q *memTagQuerier) *service.Service {
	users := fakeUserReader{
		users: map[int64]contracts.UserSummary{
			1: {ID: 1, Name: "Alice", Slug: "alice"},
			2: {ID: 2, Name: "Bob", Slug: "bob"},
		},
	}
	books := fakeBookReader{
		books: map[int64]contracts.BookSummary{
			10: {ID: 10, Name: "Designing Data-Intensive Applications", Slug: "ddia", CoverImageURL: "/covers/ddia.jpg"},
			11: {ID: 11, Name: "Clean Architecture", Slug: "clean-arch", CoverImageURL: "/covers/clean.jpg"},
		},
	}
	return service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxMgr{}, users, books)
}

func TestNormalizeTagSlug_VietnameseAndWhitespace(t *testing.T) {
	require.Equal(t, "da-doc", service.NormalizeTagSlug("Đã đọc"))
	require.Equal(t, "yeu-thich", service.NormalizeTagSlug("Yêu thích"))
	require.Equal(t, "sach-da-doc", service.NormalizeTagSlug("  Sách   Đã Đọc!!  "))
	require.Equal(t, "system-design", service.NormalizeTagSlug("System design"))
}

func TestListMyShelves_DefaultsFirstAndHasBook(t *testing.T) {
	q := newMemTagQuerier()
	svc := newTestService(q)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	bookID := int64(10)
	shelves, err := svc.ListMyShelves(ctx, &bookID)
	require.NoError(t, err)
	require.Len(t, shelves, 2)
	require.Equal(t, "da-doc", shelves[0].Slug)
	require.Nil(t, shelves[0].UserTagID)
	require.False(t, shelves[0].HasBook)
	require.Equal(t, "yeu-thich", shelves[1].Slug)

	// Toggle "da-doc" and create a custom collection
	_, err = svc.ToggleBook(ctx, service.ToggleBookInput{Slug: "da-doc", TaggableID: 10})
	require.NoError(t, err)
	_, err = svc.CreateCollection(ctx, service.CreateCollectionInput{Name: "System design", Visibility: "private"})
	require.NoError(t, err)

	shelves, err = svc.ListMyShelves(ctx, &bookID)
	require.NoError(t, err)
	require.Len(t, shelves, 3)
	require.Equal(t, "da-doc", shelves[0].Slug)
	require.True(t, shelves[0].HasBook)
	require.NotNil(t, shelves[0].UserTagID)
	require.Equal(t, "yeu-thich", shelves[1].Slug)
	require.Equal(t, "system-design", shelves[2].Slug)
	require.Equal(t, "private", shelves[2].Visibility)
}

func TestCreateCollection_SharedTagAndConflictAndAtomicBook(t *testing.T) {
	q := newMemTagQuerier()
	svc := newTestService(q)
	ctx1 := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
	ctx2 := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})

	// Reject default shelf name
	_, err := svc.CreateCollection(ctx1, service.CreateCollectionInput{Name: "Đã đọc"})
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindConflict, appErr.Kind)

	// User 1 creates "System design" with book 10 atomically
	book10 := int64(10)
	col1, err := svc.CreateCollection(ctx1, service.CreateCollectionInput{
		Name:       "System design",
		Visibility: "private",
		BookID:     &book10,
	})
	require.NoError(t, err)
	require.Equal(t, "system-design", col1.Tag.Slug)
	require.Equal(t, "private", col1.UserTag.Visibility)
	require.Equal(t, int32(1), col1.UserTag.BooksCount)
	require.Equal(t, "/covers/ddia.jpg", col1.UserTag.CoverImageUrl)

	// Duplicate for same user -> Conflict
	_, err = svc.CreateCollection(ctx1, service.CreateCollectionInput{Name: "system design"})
	require.Error(t, err)
	appErr, ok = apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindConflict, appErr.Kind)

	// User 2 creates "System design" -> shares same TagID, independent UserTag
	col2, err := svc.CreateCollection(ctx2, service.CreateCollectionInput{Name: "System design"})
	require.NoError(t, err)
	require.Equal(t, col1.Tag.ID, col2.Tag.ID)
	require.NotEqual(t, col1.UserTag.ID, col2.UserTag.ID)
	require.Equal(t, "public", col2.UserTag.Visibility)
}

func TestToggleBook_LazyDefaultAndCoverImageRecompute(t *testing.T) {
	q := newMemTagQuerier()
	svc := newTestService(q)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	// Add book 10 to default shelf "da-doc"
	res, err := svc.ToggleBook(ctx, service.ToggleBookInput{Slug: "da-doc", TaggableID: 10})
	require.NoError(t, err)
	require.True(t, res.Added)
	require.Equal(t, int32(1), res.BooksCount)
	require.Equal(t, "/covers/ddia.jpg", res.CoverImageURL)

	// Add book 11 -> cover becomes clean.jpg
	res, err = svc.ToggleBook(ctx, service.ToggleBookInput{Slug: "da-doc", TaggableID: 11})
	require.NoError(t, err)
	require.True(t, res.Added)
	require.Equal(t, int32(2), res.BooksCount)
	require.Equal(t, "/covers/clean.jpg", res.CoverImageURL)

	// Remove book 11 -> cover recomputes back to ddia.jpg
	res, err = svc.ToggleBook(ctx, service.ToggleBookInput{Slug: "da-doc", TaggableID: 11})
	require.NoError(t, err)
	require.False(t, res.Added)
	require.Equal(t, int32(1), res.BooksCount)
	require.Equal(t, "/covers/ddia.jpg", res.CoverImageURL)

	// Remove book 10 -> cover resets to ""
	res, err = svc.ToggleBook(ctx, service.ToggleBookInput{Slug: "da-doc", TaggableID: 10})
	require.NoError(t, err)
	require.False(t, res.Added)
	require.Equal(t, int32(0), res.BooksCount)
	require.Equal(t, "", res.CoverImageURL)
}

func TestUpdateCollection_VisibilityAndMetadata(t *testing.T) {
	q := newMemTagQuerier()
	svc := newTestService(q)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	_, err := svc.CreateCollection(ctx, service.CreateCollectionInput{Name: "System design", Visibility: "public"})
	require.NoError(t, err)

	priv := "private"
	desc := "Ghi chú riêng"
	updated, err := svc.UpdateCollection(ctx, service.UpdateCollectionInput{
		Slug:        "system-design",
		Visibility:  &priv,
		Description: &desc,
	})
	require.NoError(t, err)
	require.Equal(t, "private", updated.UserTag.Visibility)
	require.Equal(t, "Ghi chú riêng", updated.UserTag.Description)
}

func TestListCollections_OwnerSeesPrivateGuestSeesOnlyPublic(t *testing.T) {
	q := newMemTagQuerier()
	svc := newTestService(q)
	ctxAlice := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
	ctxBob := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})

	_, err := svc.CreateCollection(ctxAlice, service.CreateCollectionInput{Name: "Private Shelf", Visibility: "private"})
	require.NoError(t, err)
	_, err = svc.CreateCollection(ctxAlice, service.CreateCollectionInput{Name: "Public Shelf", Visibility: "public"})
	require.NoError(t, err)

	p := httpkit.Pagination{Page: 1, PerPage: 20}
	aliceList, _, err := svc.ListCollections(ctxAlice, "alice", "", p)
	require.NoError(t, err)
	require.Len(t, aliceList, 2)

	bobList, _, err := svc.ListCollections(ctxBob, "alice", "", p)
	require.NoError(t, err)
	require.Len(t, bobList, 1)
	require.Equal(t, "public-shelf", bobList[0].Tag.Slug)

	guestList, _, err := svc.ListCollections(context.Background(), "alice", "", p)
	require.NoError(t, err)
	require.Len(t, guestList, 1)
}

func TestCollectionDetail_PrivateShelfReturns404ForOtherUser(t *testing.T) {
	q := newMemTagQuerier()
	svc := newTestService(q)
	ctxAlice := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
	ctxBob := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})

	// Alice has private "system-design", Bob has public "system-design"
	_, err := svc.CreateCollection(ctxAlice, service.CreateCollectionInput{Name: "System design", Visibility: "private"})
	require.NoError(t, err)
	_, err = svc.CreateCollection(ctxBob, service.CreateCollectionInput{Name: "System design", Visibility: "public"})
	require.NoError(t, err)

	p := httpkit.Pagination{Page: 1, PerPage: 20}
	// Bob requesting Alice's private shelf must get NotFound (not fall back to Bob's)
	_, err = svc.CollectionDetail(ctxBob, "system-design", "alice", p)
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindNotFound, appErr.Kind)

	// Alice can view her own private shelf
	res, err := svc.CollectionDetail(ctxAlice, "system-design", "alice", p)
	require.NoError(t, err)
	require.Equal(t, int64(1), res.Collection.UserTag.UserID)
}

func TestCollectionDetail_MapsSortValue1ToVotesCount(t *testing.T) {
	q := newMemTagQuerier()
	svc := newTestService(q)
	ctxAlice := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	book10 := int64(10)
	_, err := svc.CreateCollection(ctxAlice, service.CreateCollectionInput{
		Name:   "Top Tech",
		BookID: &book10,
	})
	require.NoError(t, err)

	// Update sort_value_1 directly in store
	for id := range q.taggings {
		require.NoError(t, q.UpdateTaggingSortValue1(ctxAlice, gen.UpdateTaggingSortValue1Params{
			ID:         id,
			SortValue1: 9,
		}))
	}

	res, err := svc.CollectionDetail(ctxAlice, "top-tech", "alice", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Len(t, res.Items, 1)
	require.Equal(t, int32(9), res.Items[0].VotesCount)
}

func TestCollectionDetail_WithoutUserSlugAggregatesUniquePublicBooks(t *testing.T) {
	q := newMemTagQuerier()
	svc := newTestService(q)
	ctxAlice := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
	ctxBob := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})

	book10 := int64(10)

	// Alice (public) has book 10 and book 11
	_, err := svc.CreateCollection(ctxAlice, service.CreateCollectionInput{Name: "Tiểu thuyết Việt Nam", Visibility: "public", BookID: &book10})
	require.NoError(t, err)
	_, err = svc.ToggleBook(ctxAlice, service.ToggleBookInput{Slug: "tieu-thuyet-viet-nam", TaggableID: 11})
	require.NoError(t, err)

	// Bob (public) also has book 10 -> should be deduplicated when userSlug is empty
	_, err = svc.CreateCollection(ctxBob, service.CreateCollectionInput{Name: "Tiểu thuyết Việt Nam", Visibility: "public", BookID: &book10})
	require.NoError(t, err)

	// With ?user=bob -> only 1 book
	bobOnly, err := svc.CollectionDetail(ctxBob, "tieu-thuyet-viet-nam", "bob", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Len(t, bobOnly.Items, 1)
	require.Equal(t, int32(1), bobOnly.Collection.UserTag.BooksCount)

	// Without userSlug (even when logged in as Bob) -> 2 unique books (10 and 11), no duplicates
	aggregated, err := svc.CollectionDetail(ctxBob, "tieu-thuyet-viet-nam", "", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Len(t, aggregated.Items, 2)
	require.Equal(t, int32(2), aggregated.Collection.UserTag.BooksCount)
	require.Nil(t, aggregated.Collection.Owner)
}

func TestService_RemoveBookFromAllUserShelves(t *testing.T) {
	t.Run("removes book from all shelves of user and recalculates stats and cover", func(t *testing.T) {
		q := newMemTagQuerier()
		svc := newTestService(q)
		ctxAlice := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
		ctxBob := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})

		// Alice has book 11 then book 10 in "Yêu thích", and only book 10 in "Đã đọc"
		_, err := svc.ToggleBook(ctxAlice, service.ToggleBookInput{Slug: "yeu-thich", TaggableID: 11})
		require.NoError(t, err)
		_, err = svc.ToggleBook(ctxAlice, service.ToggleBookInput{Slug: "yeu-thich", TaggableID: 10})
		require.NoError(t, err)
		_, err = svc.ToggleBook(ctxAlice, service.ToggleBookInput{Slug: "da-doc", TaggableID: 10})
		require.NoError(t, err)

		// Bob also has book 10 in "Đã đọc" -> must remain untouched
		_, err = svc.ToggleBook(ctxBob, service.ToggleBookInput{Slug: "da-doc", TaggableID: 10})
		require.NoError(t, err)

		err = svc.RemoveBookFromAllUserShelves(context.Background(), 1, 10)
		require.NoError(t, err)

		// Alice's shelves updated
		shelves, err := svc.ListMyShelves(ctxAlice, nil)
		require.NoError(t, err)
		bySlug := make(map[string]service.MyShelfItem, len(shelves))
		for _, s := range shelves {
			bySlug[s.Slug] = s
		}
		require.Equal(t, int32(1), bySlug["yeu-thich"].BooksCount)
		require.Equal(t, "/covers/clean.jpg", bySlug["yeu-thich"].CoverImageURL)
		require.Equal(t, int32(0), bySlug["da-doc"].BooksCount)
		require.Equal(t, "", bySlug["da-doc"].CoverImageURL)

		// Bob's shelf untouched
		bobDetail, err := svc.CollectionDetail(ctxBob, "da-doc", "bob", httpkit.Pagination{Page: 1, PerPage: 20})
		require.NoError(t, err)
		require.Equal(t, int32(1), bobDetail.Collection.UserTag.BooksCount)
		require.Len(t, bobDetail.Items, 1)
	})

	t.Run("noop when book is not in any shelf", func(t *testing.T) {
		q := newMemTagQuerier()
		svc := newTestService(q)
		err := svc.RemoveBookFromAllUserShelves(context.Background(), 1, 999)
		require.NoError(t, err)
	})

	t.Run("propagates error when bookReader fails resolving remaining shelf cover", func(t *testing.T) {
		q := newMemTagQuerier()
		failingReader := &failingBookReader{err: errors.New("db timeout")}
		svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxMgr{}, fakeUserReader{}, failingReader)

		ctxAlice := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
		_, err := svc.ToggleBook(ctxAlice, service.ToggleBookInput{Slug: "yeu-thich", TaggableID: 11})
		require.NoError(t, err)
		_, err = svc.ToggleBook(ctxAlice, service.ToggleBookInput{Slug: "yeu-thich", TaggableID: 10})
		require.NoError(t, err)

		failingReader.failGetByIDs = true
		err = svc.RemoveBookFromAllUserShelves(context.Background(), 1, 10)
		require.Error(t, err)
	})
}

type failingBookReader struct {
	failGetByIDs bool
	err          error
}

func (f *failingBookReader) GetBySlugOrID(ctx context.Context, slugOrID string) (contracts.BookSummary, error) {
	id, _ := strconv.ParseInt(slugOrID, 10, 64)
	return contracts.BookSummary{ID: id, CoverImageURL: "/covers/clean.jpg"}, nil
}

func (f *failingBookReader) GetByProductKey(ctx context.Context, key string) (contracts.BookSummary, error) {
	return contracts.BookSummary{ID: 10, CoverImageURL: "/covers/clean.jpg"}, nil
}

func (f *failingBookReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.BookSummary, error) {
	if f.failGetByIDs {
		return nil, f.err
	}
	out := make(map[int64]contracts.BookSummary, len(ids))
	for _, id := range ids {
		out[id] = contracts.BookSummary{ID: id, CoverImageURL: "/covers/clean.jpg"}
	}
	return out, nil
}

