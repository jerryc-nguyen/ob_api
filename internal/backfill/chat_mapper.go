package backfill

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

type LegacyChatRoom struct {
	ID             int64
	ParticipantIDs []int64
	CreatorID      *int64
	LastMessage    string
	RealUpdatedAt  *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type PlannedConversation struct {
	ID             int64
	Kind           string
	DirectKey      *string
	ParticipantIDs []int64
	CreatorID      *int64
	LastMessage    string
	LastMessageAt  *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func CanonicalDirectKey(a, b int64) string {
	if a > b {
		a, b = b, a
	}
	return fmt.Sprintf("%d:%d", a, b)
}

func PlanLegacyChatRoomMigration(rooms []LegacyChatRoom, validUsers map[int64]bool) ([]PlannedConversation, map[int64]int64, map[int64]bool) {
	planned := make([]PlannedConversation, 0, len(rooms))
	remaps := make(map[int64]int64)
	plannedIDs := make(map[int64]bool, len(rooms))
	seenDirect := make(map[string]int64)

	for _, r := range rooms {
		seen := make(map[int64]bool, len(r.ParticipantIDs))
		validParticipants := make([]int64, 0, len(r.ParticipantIDs))
		for _, uid := range r.ParticipantIDs {
			if validUsers[uid] && !seen[uid] {
				seen[uid] = true
				validParticipants = append(validParticipants, uid)
			}
		}
		sort.Slice(validParticipants, func(i, j int) bool { return validParticipants[i] < validParticipants[j] })

		if len(validParticipants) < 2 {
			continue
		}

		kind := "group"
		var directKey *string
		if len(validParticipants) == 2 {
			kind = "direct"
			dk := CanonicalDirectKey(validParticipants[0], validParticipants[1])
			if canonicalID, exists := seenDirect[dk]; exists {
				remaps[r.ID] = canonicalID
				continue
			}
			seenDirect[dk] = r.ID
			directKey = &dk
		}

		var creatorID *int64
		if r.CreatorID != nil && validUsers[*r.CreatorID] {
			c := *r.CreatorID
			creatorID = &c
		}

		plannedIDs[r.ID] = true
		planned = append(planned, PlannedConversation{
			ID:             r.ID,
			Kind:           kind,
			DirectKey:      directKey,
			ParticipantIDs: validParticipants,
			CreatorID:      creatorID,
			LastMessage:    r.LastMessage,
			LastMessageAt:  r.RealUpdatedAt,
			CreatedAt:      r.CreatedAt,
			UpdatedAt:      r.UpdatedAt,
		})
	}

	return planned, remaps, plannedIDs
}

func MapLegacyChatMemberStatus(status int) string {
	switch status {
	case 1:
		return "left"
	default:
		return "active"
	}
}

func MapLegacyMessageKind(contentType int) string {
	switch contentType {
	case 1:
		return "image"
	case 2:
		return "sticker"
	default:
		return "text"
	}
}

func BuildLegacyMessageMeta(raw []byte, chatType int) []byte {
	parsed := make(map[string]any)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &parsed); err != nil {
			parsed = make(map[string]any)
		}
	}
	if chatType == 1 {
		parsed["legacy_chat_type"] = "swap_session"
	}
	if len(parsed) == 0 {
		return []byte("{}")
	}
	out, err := json.Marshal(parsed)
	if err != nil {
		return []byte("{}")
	}
	return out
}
