package service_test

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/comments/service"
	"ob_v2/api/internal/modules/comments/store/gen"
	"ob_v2/api/internal/platform/httpkit"
)

type fakeTxMgr struct{}

func (fakeTxMgr) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return fn(ctx, nil)
}

type fakeUserReader struct {
	users map[int64]contracts.UserSummary
}

func (f fakeUserReader) GetByID(ctx context.Context, id int64) (contracts.UserSummary, error) {
	return f.users[id], nil
}
func (f fakeUserReader) GetBySlug(ctx context.Context, slug string) (contracts.UserSummary, error) {
	return contracts.UserSummary{}, nil
}
func (f fakeUserReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.UserSummary, error) {
	return f.users, nil
}
func (f fakeUserReader) SearchByQuery(ctx context.Context, query string, limit int32) ([]contracts.UserSummary, error) {
	out := make([]contracts.UserSummary, 0, len(f.users))
	for _, u := range f.users {
		out = append(out, u)
	}
	return out, nil
}
func (f fakeUserReader) GetBySlugs(ctx context.Context, slugs []string) (map[string]contracts.UserSummary, error) {
	out := make(map[string]contracts.UserSummary)
	for _, slug := range slugs {
		for _, u := range f.users {
			if u.Slug == slug {
				out[slug] = u
			}
		}
	}
	return out, nil
}

type fakeTargetHook struct {
	existing  map[int64]bool
	syncCalls int
}

func (h *fakeTargetHook) Exists(ctx context.Context, targetID int64) (bool, error) {
	return h.existing[targetID], nil
}

func (h *fakeTargetHook) SyncCountTx(ctx context.Context, tx pgx.Tx, targetID int64) error {
	h.syncCalls++
	return nil
}

type memCommentQuerier struct {
	comments map[int64]gen.Comment
	mentions map[int64][]int64
	voted    map[int64]map[int64]bool
	nextID   int64
}

func newMemCommentQuerier() *memCommentQuerier {
	return &memCommentQuerier{
		comments: make(map[int64]gen.Comment),
		mentions: make(map[int64][]int64),
		voted:    make(map[int64]map[int64]bool),
		nextID:   1,
	}
}

func (m *memCommentQuerier) topComments(targetType string, targetID int64) []gen.Comment {
	var out []gen.Comment
	for _, c := range m.comments {
		if c.CommentableType == targetType && c.CommentableID == targetID && c.ParentID == nil {
			out = append(out, c)
		}
	}
	return out
}

func (m *memCommentQuerier) ListTopCommentsNewest(ctx context.Context, arg gen.ListTopCommentsNewestParams) ([]gen.Comment, error) {
	out := m.topComments(arg.CommentableType, arg.CommentableID)
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (m *memCommentQuerier) ListTopCommentsOldest(ctx context.Context, arg gen.ListTopCommentsOldestParams) ([]gen.Comment, error) {
	out := m.topComments(arg.CommentableType, arg.CommentableID)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *memCommentQuerier) ListTopCommentsTop(ctx context.Context, arg gen.ListTopCommentsTopParams) ([]gen.Comment, error) {
	out := m.topComments(arg.CommentableType, arg.CommentableID)
	sort.Slice(out, func(i, j int) bool {
		if out[i].CachedVotesUp != out[j].CachedVotesUp {
			return out[i].CachedVotesUp > out[j].CachedVotesUp
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (m *memCommentQuerier) CountTopComments(ctx context.Context, arg gen.CountTopCommentsParams) (int64, error) {
	return int64(len(m.topComments(arg.CommentableType, arg.CommentableID))), nil
}

func (m *memCommentQuerier) CountAllComments(ctx context.Context, arg gen.CountAllCommentsParams) (int64, error) {
	var cnt int64
	for _, c := range m.comments {
		if c.CommentableType == arg.CommentableType && c.CommentableID == arg.CommentableID {
			cnt++
		}
	}
	return cnt, nil
}

func (m *memCommentQuerier) ListRepliesByParentIDs(ctx context.Context, parentIDs []int64) ([]gen.Comment, error) {
	set := make(map[int64]bool, len(parentIDs))
	for _, id := range parentIDs {
		set[id] = true
	}
	var out []gen.Comment
	for _, c := range m.comments {
		if c.ParentID != nil && set[*c.ParentID] {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *memCommentQuerier) GetCommentByID(ctx context.Context, id int64) (gen.Comment, error) {
	c, ok := m.comments[id]
	if !ok {
		return gen.Comment{}, pgx.ErrNoRows
	}
	return c, nil
}

func (m *memCommentQuerier) CreateComment(ctx context.Context, arg gen.CreateCommentParams) (gen.Comment, error) {
	id := m.nextID
	m.nextID++
	now := time.Now().UTC()
	c := gen.Comment{
		ID:              id,
		CommentableType: arg.CommentableType,
		CommentableID:   arg.CommentableID,
		UserID:          arg.UserID,
		ParentID:        arg.ParentID,
		Comment:         arg.Comment,
		CreatedAt:       pgtype.Timestamptz{Time: now, Valid: true},
		UpdatedAt:       pgtype.Timestamptz{Time: now, Valid: true},
	}
	m.comments[id] = c
	return c, nil
}

func (m *memCommentQuerier) UpdateCommentBody(ctx context.Context, arg gen.UpdateCommentBodyParams) (gen.Comment, error) {
	c, ok := m.comments[arg.ID]
	if !ok {
		return gen.Comment{}, pgx.ErrNoRows
	}
	c.Comment = arg.Comment
	c.UpdatedAt = pgtype.Timestamptz{Time: c.CreatedAt.Time.Add(5 * time.Second), Valid: true}
	m.comments[arg.ID] = c
	return c, nil
}

func (m *memCommentQuerier) DeleteCommentByID(ctx context.Context, id int64) error {
	delete(m.comments, id)
	for cid, c := range m.comments {
		if c.ParentID != nil && *c.ParentID == id {
			delete(m.comments, cid)
		}
	}
	return nil
}

func (m *memCommentQuerier) ListUserVotedCommentIDs(ctx context.Context, arg gen.ListUserVotedCommentIDsParams) ([]int64, error) {
	var out []int64
	uVotes := m.voted[arg.UserID]
	for _, id := range arg.Column2 {
		if uVotes[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

func (m *memCommentQuerier) ListThreadParticipantUserIDs(ctx context.Context, arg gen.ListThreadParticipantUserIDsParams) ([]int64, error) {
	seen := make(map[int64]bool)
	var out []int64
	for _, c := range m.comments {
		if c.CommentableType == arg.CommentableType && c.CommentableID == arg.CommentableID && !seen[c.UserID] {
			seen[c.UserID] = true
			out = append(out, c.UserID)
		}
	}
	return out, nil
}

func (m *memCommentQuerier) ListMentionsByCommentIDs(ctx context.Context, ids []int64) ([]gen.ListMentionsByCommentIDsRow, error) {
	var out []gen.ListMentionsByCommentIDsRow
	for _, cid := range ids {
		for _, uid := range m.mentions[cid] {
			out = append(out, gen.ListMentionsByCommentIDsRow{CommentID: cid, MentionedUserID: uid})
		}
	}
	return out, nil
}

func (m *memCommentQuerier) DeleteMentionsByCommentID(ctx context.Context, commentID int64) error {
	delete(m.mentions, commentID)
	return nil
}

func (m *memCommentQuerier) InsertCommentMention(ctx context.Context, arg gen.InsertCommentMentionParams) error {
	m.mentions[arg.CommentID] = append(m.mentions[arg.CommentID], arg.MentionedUserID)
	return nil
}

func TestCommentLifecycle_1LevelReply_Edit_Delete_List(t *testing.T) {
	q := newMemCommentQuerier()
	hook := &fakeTargetHook{existing: map[int64]bool{42: true}}
	ur := fakeUserReader{users: map[int64]contracts.UserSummary{
		1: {ID: 1, Name: "Minh Anh", Slug: "minh-anh"},
		2: {ID: 2, Name: "Lan Chi", Slug: "lan-chi"},
	}}
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxMgr{}, ur, map[string]contracts.CommentTargetHook{
		"Post": hook,
	})

	ctxUser1 := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
	ctxUser2 := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})

	// 1. Create top-level comment
	root, err := svc.CreateComment(ctxUser1, service.CreateCommentInput{
		CommentableType: "Post",
		CommentableID:   42,
		Comment:         "Review rất sâu sắc!",
	})
	require.NoError(t, err)
	require.Nil(t, root.Comment.ParentID)
	require.Equal(t, 1, hook.syncCalls)

	// 2. Reply to root (level 1)
	rootID := root.Comment.ID
	reply1, err := svc.CreateComment(ctxUser2, service.CreateCommentInput{
		CommentableType: "Post",
		CommentableID:   42,
		Comment:         "Đồng ý với bạn!",
		ParentID:        &rootID,
	})
	require.NoError(t, err)
	require.NotNil(t, reply1.Comment.ParentID)
	require.Equal(t, rootID, *reply1.Comment.ParentID)

	// 3. Reply to reply1 with @mention markup -> normalized to rootID + persists mention
	reply1ID := reply1.Comment.ID
	reply2, err := svc.CreateComment(ctxUser1, service.CreateCommentInput{
		CommentableType: "Post",
		CommentableID:   42,
		Comment:         "@[Lan Chi](lan-chi) cảm ơn bạn!",
		ParentID:        &reply1ID,
	})
	require.NoError(t, err)
	require.NotNil(t, reply2.Comment.ParentID)
	require.Equal(t, rootID, *reply2.Comment.ParentID)
	require.Len(t, reply2.Mentions, 1)
	require.Equal(t, "lan-chi", reply2.Mentions[0].Slug)

	// SearchMentions returns participants
	candidates, err := svc.SearchMentions(ctxUser1, service.SearchMentionsInput{
		Query:           "",
		CommentableType: "Post",
		CommentableID:   42,
		Limit:           8,
	})
	require.NoError(t, err)
	require.NotEmpty(t, candidates)

	// 4. Edit comment: forbidden for non-owner, allowed for owner
	_, err = svc.UpdateComment(ctxUser2, rootID, "Hacked")
	require.Error(t, err)

	edited, err := svc.UpdateComment(ctxUser1, rootID, "Review rất sâu sắc và chi tiết!")
	require.NoError(t, err)
	require.Equal(t, "Review rất sâu sắc và chi tiết!", edited.Comment.Comment)
	require.True(t, edited.IsEdited)

	// 5. List comments with voted_by_me
	q.voted[2] = map[int64]bool{rootID: true}
	listRes, err := svc.ListComments(ctxUser2, service.ListCommentsInput{
		CommentableType: "Post",
		CommentableID:   42,
		Sort:            "newest",
		Pagination:      httpkit.Pagination{Page: 1, PerPage: 10},
	})
	require.NoError(t, err)
	require.Equal(t, int64(3), listRes.TotalComments)
	require.Len(t, listRes.Items, 1)
	require.True(t, listRes.Items[0].VotedByMe)
	require.True(t, listRes.Items[0].IsEdited)
	require.Len(t, listRes.Items[0].Replies, 2)

	// 6. Delete root comment -> cascades replies & calls SyncCountTx
	err = svc.DeleteComment(ctxUser2, rootID)
	require.Error(t, err)

	err = svc.DeleteComment(ctxUser1, rootID)
	require.NoError(t, err)
	require.Empty(t, q.comments)
}
