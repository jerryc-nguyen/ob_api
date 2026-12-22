package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/comments/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type ListCommentsInput struct {
	CommentableType string
	CommentableID   int64
	Sort            string
	Pagination      httpkit.Pagination
}

type ListCommentsResult struct {
	Items         []CommentThreadHydrated
	Meta          httpkit.PaginationMeta
	TotalComments int64
}

type CreateCommentInput struct {
	CommentableType string
	CommentableID   int64
	Comment         string
	ParentID        *int64
}

func normalizeCommentableType(raw string) string {
	switch strings.TrimSpace(raw) {
	case "Post", "ProductReview":
		return "Post"
	default:
		return strings.TrimSpace(raw)
	}
}

func isCommentEdited(c gen.Comment) bool {
	if !c.CreatedAt.Valid || !c.UpdatedAt.Valid {
		return false
	}
	return c.UpdatedAt.Time.Sub(c.CreatedAt.Time) > time.Second
}

func (s *Service) ListComments(ctx context.Context, input ListCommentsInput) (ListCommentsResult, error) {
	targetType := normalizeCommentableType(input.CommentableType)
	if _, ok := s.targetHooks[targetType]; !ok {
		return ListCommentsResult{}, apperr.Validation("Loại đối tượng bình luận không hợp lệ", nil)
	}
	if input.CommentableID <= 0 {
		return ListCommentsResult{}, apperr.Validation("ID đối tượng không hợp lệ", nil)
	}

	limit := int32(input.Pagination.PerPage)
	offset := int32(input.Pagination.Offset())

	var (
		topRows []gen.Comment
		err     error
	)
	switch input.Sort {
	case "oldest":
		topRows, err = s.queries.ListTopCommentsOldest(ctx, gen.ListTopCommentsOldestParams{
			CommentableType: targetType,
			CommentableID:   input.CommentableID,
			Limit:           limit,
			Offset:          offset,
		})
	case "top":
		topRows, err = s.queries.ListTopCommentsTop(ctx, gen.ListTopCommentsTopParams{
			CommentableType: targetType,
			CommentableID:   input.CommentableID,
			Limit:           limit,
			Offset:          offset,
		})
	default:
		topRows, err = s.queries.ListTopCommentsNewest(ctx, gen.ListTopCommentsNewestParams{
			CommentableType: targetType,
			CommentableID:   input.CommentableID,
			Limit:           limit,
			Offset:          offset,
		})
	}
	if err != nil {
		return ListCommentsResult{}, apperr.Internal("Không thể tải danh sách bình luận", err)
	}

	topTotal, err := s.queries.CountTopComments(ctx, gen.CountTopCommentsParams{
		CommentableType: targetType,
		CommentableID:   input.CommentableID,
	})
	if err != nil {
		return ListCommentsResult{}, apperr.Internal("Không thể đếm bình luận", err)
	}

	allTotal, err := s.queries.CountAllComments(ctx, gen.CountAllCommentsParams{
		CommentableType: targetType,
		CommentableID:   input.CommentableID,
	})
	if err != nil {
		return ListCommentsResult{}, apperr.Internal("Không thể đếm tổng bình luận", err)
	}

	totalPages := int(math.Ceil(float64(topTotal) / float64(input.Pagination.PerPage)))
	meta := httpkit.PaginationMeta{
		CurrentPage: input.Pagination.Page,
		TotalPages:  totalPages,
		TotalCount:  topTotal,
	}
	if len(topRows) == 0 {
		return ListCommentsResult{
			Items:         []CommentThreadHydrated{},
			Meta:          meta,
			TotalComments: allTotal,
		}, nil
	}

	parentIDs := make([]int64, 0, len(topRows))
	allCommentIDs := make([]int64, 0, len(topRows)*2)
	userIDSet := make(map[int64]struct{})

	for _, r := range topRows {
		parentIDs = append(parentIDs, r.ID)
		allCommentIDs = append(allCommentIDs, r.ID)
		if r.UserID > 0 {
			userIDSet[r.UserID] = struct{}{}
		}
	}

	replyRows, err := s.queries.ListRepliesByParentIDs(ctx, parentIDs)
	if err != nil {
		return ListCommentsResult{}, apperr.Internal("Không thể tải phản hồi", err)
	}
	for _, r := range replyRows {
		allCommentIDs = append(allCommentIDs, r.ID)
		if r.UserID > 0 {
			userIDSet[r.UserID] = struct{}{}
		}
	}

	mentionRows, mErr := s.queries.ListMentionsByCommentIDs(ctx, allCommentIDs)
	mentionsByComment := make(map[int64][]int64)
	if mErr == nil {
		for _, m := range mentionRows {
			mentionsByComment[m.CommentID] = append(mentionsByComment[m.CommentID], m.MentionedUserID)
			if m.MentionedUserID > 0 {
				userIDSet[m.MentionedUserID] = struct{}{}
			}
		}
	}

	userIDs := make([]int64, 0, len(userIDSet))
	for uid := range userIDSet {
		userIDs = append(userIDs, uid)
	}
	usersMap, err := s.userReader.GetByIDs(ctx, userIDs)
	if err != nil {
		return ListCommentsResult{}, apperr.Internal("Không thể tải thông tin người dùng", err)
	}

	votedMap := make(map[int64]bool)
	if actor, ok := contracts.ActorFromContext(ctx); ok && len(allCommentIDs) > 0 {
		votedIDs, vErr := s.queries.ListUserVotedCommentIDs(ctx, gen.ListUserVotedCommentIDsParams{
			UserID:  actor.UserID,
			Column2: allCommentIDs,
		})
		if vErr == nil {
			for _, id := range votedIDs {
				votedMap[id] = true
			}
		}
	}

	hydrateOne := func(c gen.Comment) CommentHydrated {
		var uPtr *contracts.UserSummary
		if u, ok := usersMap[c.UserID]; ok {
			uCopy := u
			uPtr = &uCopy
		}
		var mentions []contracts.UserSummary
		for _, mid := range mentionsByComment[c.ID] {
			if mu, ok := usersMap[mid]; ok {
				mentions = append(mentions, mu)
			}
		}
		return CommentHydrated{
			Comment:   c,
			User:      uPtr,
			Mentions:  mentions,
			VotedByMe: votedMap[c.ID],
			IsEdited:  isCommentEdited(c),
		}
	}

	repliesByParent := make(map[int64][]CommentHydrated)
	for _, r := range replyRows {
		if r.ParentID == nil {
			continue
		}
		pid := *r.ParentID
		repliesByParent[pid] = append(repliesByParent[pid], hydrateOne(r))
	}

	items := make([]CommentThreadHydrated, 0, len(topRows))
	for _, top := range topRows {
		replies := repliesByParent[top.ID]
		if replies == nil {
			replies = []CommentHydrated{}
		}
		items = append(items, CommentThreadHydrated{
			CommentHydrated: hydrateOne(top),
			Replies:         replies,
		})
	}

	return ListCommentsResult{
		Items:         items,
		Meta:          meta,
		TotalComments: allTotal,
	}, nil
}

func (s *Service) CreateComment(ctx context.Context, input CreateCommentInput) (CommentHydrated, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return CommentHydrated{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	targetType := normalizeCommentableType(input.CommentableType)
	hook, ok := s.targetHooks[targetType]
	if !ok {
		return CommentHydrated{}, apperr.Validation("Loại đối tượng không hợp lệ", nil)
	}
	if input.CommentableID <= 0 {
		return CommentHydrated{}, apperr.Validation("ID đối tượng không hợp lệ", nil)
	}

	exists, err := hook.Exists(ctx, input.CommentableID)
	if err != nil {
		return CommentHydrated{}, apperr.Internal("Không thể kiểm tra đối tượng bình luận", err)
	}
	if !exists {
		return CommentHydrated{}, apperr.NotFound("Không tìm thấy bài viết", nil)
	}

	text := strings.TrimSpace(input.Comment)
	if text == "" {
		return CommentHydrated{}, apperr.Validation("Nội dung bình luận không được để trống", nil)
	}

	// Enforce 1-level reply depth: if replying to a reply, attach to its root parent.
	var resolvedParentID *int64
	if input.ParentID != nil && *input.ParentID > 0 {
		parent, pErr := s.queries.GetCommentByID(ctx, *input.ParentID)
		if pErr != nil {
			if errors.Is(pErr, pgx.ErrNoRows) {
				return CommentHydrated{}, apperr.NotFound("Không tìm thấy bình luận gốc", pErr)
			}
			return CommentHydrated{}, apperr.Internal("Không thể tải bình luận gốc", pErr)
		}
		if parent.CommentableType != targetType || parent.CommentableID != input.CommentableID {
			return CommentHydrated{}, apperr.Validation("Bình luận gốc không thuộc bài viết này", nil)
		}
		if parent.ParentID != nil {
			rootID := *parent.ParentID
			resolvedParentID = &rootID
		} else {
			pid := parent.ID
			resolvedParentID = &pid
		}
	}

	mentionedUsers, err := s.resolveMentions(ctx, text)
	if err != nil {
		return CommentHydrated{}, apperr.Internal("Không thể xử lý người được nhắc tới", err)
	}

	var created gen.Comment
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)
		c, err := qtx.CreateComment(ctx, gen.CreateCommentParams{
			CommentableType: targetType,
			CommentableID:   input.CommentableID,
			UserID:          actor.UserID,
			ParentID:        resolvedParentID,
			Comment:         text,
		})
		if err != nil {
			return err
		}
		created = c
		if err := syncCommentMentionsTx(ctx, qtx, c.ID, mentionedUsers); err != nil {
			return err
		}
		return hook.SyncCountTx(ctx, tx, input.CommentableID)
	})
	if err != nil {
		return CommentHydrated{}, apperr.Internal("Không thể bình luận", err)
	}

	var uPtr *contracts.UserSummary
	if u, uErr := s.userReader.GetByID(ctx, actor.UserID); uErr == nil {
		uPtr = &u
	}
	return CommentHydrated{
		Comment:   created,
		User:      uPtr,
		Mentions:  mentionedUsers,
		VotedByMe: false,
		IsEdited:  false,
	}, nil
}

func (s *Service) UpdateComment(ctx context.Context, commentID int64, body string) (CommentHydrated, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return CommentHydrated{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	text := strings.TrimSpace(body)
	if text == "" {
		return CommentHydrated{}, apperr.Validation("Nội dung bình luận không được để trống", nil)
	}

	existing, err := s.queries.GetCommentByID(ctx, commentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CommentHydrated{}, apperr.NotFound("Không tìm thấy bình luận", err)
		}
		return CommentHydrated{}, apperr.Internal("Không thể tải bình luận", err)
	}
	if existing.UserID != actor.UserID {
		return CommentHydrated{}, apperr.Forbidden("Bạn không có quyền chỉnh sửa bình luận này", nil)
	}

	mentionedUsers, err := s.resolveMentions(ctx, text)
	if err != nil {
		return CommentHydrated{}, apperr.Internal("Không thể xử lý người được nhắc tới", err)
	}

	var updated gen.Comment
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)
		u, err := qtx.UpdateCommentBody(ctx, gen.UpdateCommentBodyParams{
			ID:      commentID,
			Comment: text,
		})
		if err != nil {
			return err
		}
		updated = u
		return syncCommentMentionsTx(ctx, qtx, commentID, mentionedUsers)
	})
	if err != nil {
		return CommentHydrated{}, apperr.Internal("Không thể cập nhật bình luận", err)
	}

	var uPtr *contracts.UserSummary
	if u, uErr := s.userReader.GetByID(ctx, actor.UserID); uErr == nil {
		uPtr = &u
	}
	return CommentHydrated{
		Comment:   updated,
		User:      uPtr,
		Mentions:  mentionedUsers,
		VotedByMe: false,
		IsEdited:  true,
	}, nil
}

func (s *Service) DeleteComment(ctx context.Context, commentID int64) error {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	c, err := s.queries.GetCommentByID(ctx, commentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Không tìm thấy bình luận", err)
		}
		return apperr.Internal("Không thể tải bình luận", err)
	}
	if c.UserID != actor.UserID {
		return apperr.Forbidden("Bạn không có quyền xóa bình luận này", nil)
	}

	hook := s.targetHooks[c.CommentableType]
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)
		if err := qtx.DeleteCommentByID(ctx, commentID); err != nil {
			return err
		}
		if hook != nil {
			return hook.SyncCountTx(ctx, tx, c.CommentableID)
		}
		return nil
	})
	if err != nil {
		return apperr.Internal("Không thể xóa bình luận", err)
	}
	return nil
}
