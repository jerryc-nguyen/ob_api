package service

import (
	"context"
	"regexp"
	"strings"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/comments/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

const maxMentionsPerComment = 10

var mentionMarkupRe = regexp.MustCompile(`@\[[^\]]+\]\(([a-zA-Z0-9_-]+)\)`)

// ExtractMentionSlugs parses unique user slugs from @[Display Name](slug) markup.
func ExtractMentionSlugs(body string) []string {
	matches := mentionMarkupRe.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		slug := strings.TrimSpace(m[1])
		if slug == "" {
			continue
		}
		if _, dup := seen[slug]; dup {
			continue
		}
		seen[slug] = struct{}{}
		out = append(out, slug)
		if len(out) >= maxMentionsPerComment {
			break
		}
	}
	return out
}

type SearchMentionsInput struct {
	Query           string
	CommentableType string
	CommentableID   int64
	Limit           int32
}

func (s *Service) SearchMentions(ctx context.Context, input SearchMentionsInput) ([]contracts.UserSummary, error) {
	limit := input.Limit
	if limit <= 0 || limit > 20 {
		limit = 8
	}
	q := strings.TrimSpace(input.Query)
	qLower := strings.ToLower(q)

	results := make([]contracts.UserSummary, 0, limit)
	seen := make(map[int64]struct{}, limit)

	// Prioritize participants in the current thread when target is specified
	targetType := normalizeCommentableType(input.CommentableType)
	if targetType != "" && input.CommentableID > 0 {
		if participantIDs, err := s.queries.ListThreadParticipantUserIDs(ctx, gen.ListThreadParticipantUserIDsParams{
			CommentableType: targetType,
			CommentableID:   input.CommentableID,
			Limit:           limit * 2,
		}); err == nil && len(participantIDs) > 0 {
			if usersMap, uErr := s.userReader.GetByIDs(ctx, participantIDs); uErr == nil {
				for _, uid := range participantIDs {
					u, ok := usersMap[uid]
					if !ok || u.Slug == "" || u.Name == "" {
						continue
					}
					if qLower != "" &&
						!strings.Contains(strings.ToLower(u.Name), qLower) &&
						!strings.Contains(strings.ToLower(u.Slug), qLower) {
						continue
					}
					if _, dup := seen[u.ID]; dup {
						continue
					}
					seen[u.ID] = struct{}{}
					results = append(results, u)
					if int32(len(results)) >= limit {
						return results, nil
					}
				}
			}
		}
	}

	remaining := limit - int32(len(results))
	if remaining > 0 {
		found, err := s.userReader.SearchByQuery(ctx, q, limit)
		if err != nil {
			return nil, apperr.Internal("Không thể tìm kiếm người dùng", err)
		}
		for _, u := range found {
			if _, dup := seen[u.ID]; dup {
				continue
			}
			seen[u.ID] = struct{}{}
			results = append(results, u)
			if int32(len(results)) >= limit {
				break
			}
		}
	}

	return results, nil
}

func (s *Service) resolveMentions(ctx context.Context, body string) ([]contracts.UserSummary, error) {
	slugs := ExtractMentionSlugs(body)
	if len(slugs) == 0 {
		return []contracts.UserSummary{}, nil
	}
	bySlug, err := s.userReader.GetBySlugs(ctx, slugs)
	if err != nil {
		return nil, err
	}
	out := make([]contracts.UserSummary, 0, len(slugs))
	seenIDs := make(map[int64]struct{}, len(slugs))
	for _, slug := range slugs {
		if u, ok := bySlug[slug]; ok {
			if _, dup := seenIDs[u.ID]; dup {
				continue
			}
			seenIDs[u.ID] = struct{}{}
			out = append(out, u)
		}
	}
	return out, nil
}

func syncCommentMentionsTx(ctx context.Context, qtx gen.Querier, commentID int64, mentioned []contracts.UserSummary) error {
	if err := qtx.DeleteMentionsByCommentID(ctx, commentID); err != nil {
		return err
	}
	for _, u := range mentioned {
		if err := qtx.InsertCommentMention(ctx, gen.InsertCommentMentionParams{
			CommentID:       commentID,
			MentionedUserID: u.ID,
		}); err != nil {
			return err
		}
	}
	return nil
}
