package backfill

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r *Runner) migrateChatHistory(ctx context.Context) error {
	validUsers, err := r.loadValidUserIDs(ctx)
	if err != nil {
		return fmt.Errorf("load valid users: %w", err)
	}

	roomRemap, plannedIDs, err := r.migrateChatRooms(ctx, validUsers)
	if err != nil {
		return fmt.Errorf("migrate chat rooms: %w", err)
	}
	clearedAtByMember, err := r.migrateChatRoomUsers(ctx, validUsers, roomRemap, plannedIDs)
	if err != nil {
		return fmt.Errorf("migrate chat room users: %w", err)
	}
	if err := r.migrateChats(ctx, validUsers, roomRemap, plannedIDs); err != nil {
		return fmt.Errorf("migrate chats: %w", err)
	}
	if err := r.reconcileChatMetadata(ctx, clearedAtByMember); err != nil {
		return fmt.Errorf("reconcile chat metadata: %w", err)
	}
	return nil
}

func (r *Runner) loadValidUserIDs(ctx context.Context) (map[int64]bool, error) {
	rows, err := r.dst.Query(ctx, `SELECT id FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	valid := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		valid[id] = true
	}
	return valid, rows.Err()
}

func (r *Runner) migrateChatRooms(ctx context.Context, validUsers map[int64]bool) (map[int64]int64, map[int64]bool, error) {
	rows, err := r.src.Query(ctx, `
		SELECT id, COALESCE(participant_ids, '{}'), creator_id, COALESCE(last_message, ''),
		       real_updated_at, created_at, updated_at
		FROM chat_rooms
		ORDER BY id ASC`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var legacyRooms []LegacyChatRoom
	for rows.Next() {
		var (
			id             int64
			participant32s []int32
			creatorID      *int64
			lastMsg        string
			realUpdatedAt  *time.Time
			createdAt      time.Time
			updatedAt      time.Time
		)
		if err := rows.Scan(&id, &participant32s, &creatorID, &lastMsg, &realUpdatedAt, &createdAt, &updatedAt); err != nil {
			return nil, nil, err
		}
		p64 := make([]int64, len(participant32s))
		for i, p := range participant32s {
			p64[i] = int64(p)
		}
		legacyRooms = append(legacyRooms, LegacyChatRoom{
			ID:             id,
			ParticipantIDs: p64,
			CreatorID:      creatorID,
			LastMessage:    lastMsg,
			RealUpdatedAt:  realUpdatedAt,
			CreatedAt:      createdAt,
			UpdatedAt:      updatedAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	planned, remaps, plannedIDs := PlanLegacyChatRoomMigration(legacyRooms, validUsers)
	batch := &pgx.Batch{}
	for _, conv := range planned {
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO conversations (
					id, kind, direct_key, creator_id, last_message_preview, last_message_at,
					members_count, created_at, updated_at
				) OVERRIDING SYSTEM VALUE
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (id) DO NOTHING`,
				conv.ID, conv.Kind, conv.DirectKey, conv.CreatorID, conv.LastMessage,
				conv.LastMessageAt, len(conv.ParticipantIDs), conv.CreatedAt, conv.UpdatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return nil, nil, err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return nil, nil, err
	}

	r.log.Info("migrated chat_rooms", "planned", len(planned), "remaps", len(remaps), "dry_run", r.opts.DryRun)
	return remaps, plannedIDs, nil
}

type memberClearKey struct {
	ConversationID int64
	UserID         int64
}

func (r *Runner) migrateChatRoomUsers(ctx context.Context, validUsers map[int64]bool, roomRemap map[int64]int64, plannedIDs map[int64]bool) (map[memberClearKey]time.Time, error) {
	rows, err := r.src.Query(ctx, `
		SELECT cru.chat_room_id, cru.user_id, COALESCE(cru.status, 0),
		       cru.read_chats_at, cru.deleted_chats_at, cru.created_at, cru.updated_at,
		       cr.creator_id
		FROM chat_room_users cru
		JOIN chat_rooms cr ON cr.id = cru.chat_room_id
		WHERE cru.chat_room_id IS NOT NULL AND cru.user_id IS NOT NULL
		ORDER BY cru.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	clearedAtByMember := make(map[memberClearKey]time.Time)
	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			roomID, userID int64
			statusInt      int
			readAt         *time.Time
			deletedAt      *time.Time
			createdAt      time.Time
			updatedAt      time.Time
			creatorID      *int64
		)
		if err := rows.Scan(&roomID, &userID, &statusInt, &readAt, &deletedAt, &createdAt, &updatedAt, &creatorID); err != nil {
			return nil, err
		}
		if !validUsers[userID] {
			continue
		}
		if canonical, ok := roomRemap[roomID]; ok {
			roomID = canonical
		}
		if !plannedIDs[roomID] {
			continue
		}
		if deletedAt != nil {
			k := memberClearKey{ConversationID: roomID, UserID: userID}
			if prev, exists := clearedAtByMember[k]; !exists || deletedAt.After(prev) {
				clearedAtByMember[k] = *deletedAt
			}
		}
		status := MapLegacyChatMemberStatus(statusInt)
		role := "member"
		if creatorID != nil && *creatorID == userID {
			role = "owner"
		}
		count++
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO conversation_members (
					conversation_id, user_id, role, status, last_read_at, joined_at, created_at, updated_at
				)
				VALUES ($1, $2, $3, $4, $5, $6, $6, $7)
				ON CONFLICT (conversation_id, user_id) DO UPDATE SET
					status = CASE WHEN conversation_members.status = 'active' OR EXCLUDED.status = 'active' THEN 'active' ELSE EXCLUDED.status END,
					last_read_at = GREATEST(conversation_members.last_read_at, EXCLUDED.last_read_at),
					updated_at = GREATEST(conversation_members.updated_at, EXCLUDED.updated_at)`,
				roomID, userID, role, status, readAt, createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return nil, err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return nil, err
	}
	r.log.Info("migrated chat_room_users", "count", count, "dry_run", r.opts.DryRun)
	return clearedAtByMember, nil
}

func (r *Runner) migrateChats(ctx context.Context, validUsers map[int64]bool, roomRemap map[int64]int64, plannedIDs map[int64]bool) error {
	rows, err := r.src.Query(ctx, `
		SELECT id, chat_room_id, sender_id, COALESCE(message, ''),
		       COALESCE(chat_type, 0), COALESCE(content_type, 0),
		       COALESCE(meta::text, '{}'), created_at, updated_at
		FROM chats
		WHERE chat_room_id IS NOT NULL
		ORDER BY id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, roomID          int64
			senderID            *int64
			body, metaText      string
			chatType, contentTy int
			createdAt           time.Time
			updatedAt           time.Time
		)
		if err := rows.Scan(&id, &roomID, &senderID, &body, &chatType, &contentTy, &metaText, &createdAt, &updatedAt); err != nil {
			return err
		}
		if canonical, ok := roomRemap[roomID]; ok {
			roomID = canonical
		}
		if !plannedIDs[roomID] {
			continue
		}
		var validSender *int64
		if senderID != nil && validUsers[*senderID] {
			s := *senderID
			validSender = &s
		}
		kind := MapLegacyMessageKind(contentTy)
		metaJSON := BuildLegacyMessageMeta([]byte(metaText), chatType)
		count++
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO messages (
					id, conversation_id, sender_id, kind, body, meta, created_at, updated_at
				) OVERRIDING SYSTEM VALUE
				VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8)
				ON CONFLICT (id) DO NOTHING`,
				id, roomID, validSender, kind, body, string(metaJSON), createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}
	r.log.Info("migrated chats", "count", count, "dry_run", r.opts.DryRun)
	return nil
}

func (r *Runner) reconcileChatMetadata(ctx context.Context, clearedAtByMember map[memberClearKey]time.Time) error {
	if r.opts.DryRun {
		return nil
	}
	if _, err := r.dst.Exec(ctx, `
		UPDATE conversations c
		SET
			last_message_id = latest.id,
			last_message_preview = CASE
				WHEN latest.deleted_at IS NOT NULL THEN 'Message deleted'
				WHEN latest.kind = 'image' THEN 'Sent a photo'
				WHEN latest.kind = 'sticker' THEN 'Sent a sticker'
				ELSE LEFT(latest.body, 140)
			END,
			last_message_at = latest.created_at,
			members_count = COALESCE(mc.cnt, 0)
		FROM (
			SELECT DISTINCT ON (conversation_id) id, conversation_id, kind, body, deleted_at, created_at
			FROM messages
			ORDER BY conversation_id, id DESC
		) latest
		LEFT JOIN (
			SELECT conversation_id, COUNT(*)::integer AS cnt
			FROM conversation_members
			WHERE status = 'active'
			GROUP BY conversation_id
		) mc ON mc.conversation_id = latest.conversation_id
		WHERE c.id = latest.conversation_id`); err != nil {
		return err
	}

	if _, err := r.dst.Exec(ctx, `
		UPDATE conversation_members cm
		SET last_read_message_id = COALESCE((
			SELECT MAX(m.id)
			FROM messages m
			WHERE m.conversation_id = cm.conversation_id
			  AND cm.last_read_at IS NOT NULL
			  AND m.created_at <= cm.last_read_at
		), 0)
		WHERE cm.last_read_at IS NOT NULL`); err != nil {
		return err
	}

	batch := &pgx.Batch{}
	for k, deletedAt := range clearedAtByMember {
		batch.Queue(`
			UPDATE conversation_members cm
			SET cleared_before_message_id = GREATEST(cm.cleared_before_message_id, COALESCE((
				SELECT MAX(m.id)
				FROM messages m
				WHERE m.conversation_id = $1 AND m.created_at <= $3
			), 0)),
			last_read_message_id = GREATEST(cm.last_read_message_id, COALESCE((
				SELECT MAX(m.id)
				FROM messages m
				WHERE m.conversation_id = $1 AND m.created_at <= $3
			), 0))
			WHERE cm.conversation_id = $1 AND cm.user_id = $2`,
			k.ConversationID, k.UserID, deletedAt)
		if batch.Len() >= r.opts.BatchSize {
			if err := r.flushBatch(ctx, batch); err != nil {
				return err
			}
			batch = &pgx.Batch{}
		}
	}
	return r.flushBatch(ctx, batch)
}
