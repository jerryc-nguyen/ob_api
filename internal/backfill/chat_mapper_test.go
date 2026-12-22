package backfill

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCanonicalDirectKey(t *testing.T) {
	assert.Equal(t, "3:10", CanonicalDirectKey(10, 3))
	assert.Equal(t, "3:10", CanonicalDirectKey(3, 10))
}

func TestPlanLegacyChatRoomMigration_DedupAndKinds(t *testing.T) {
	validUsers := map[int64]bool{1: true, 2: true, 3: true, 10: true}
	creator := int64(10)
	rooms := []LegacyChatRoom{
		{ID: 100, ParticipantIDs: []int64{10, 3}, CreatorID: &creator},
		{ID: 105, ParticipantIDs: []int64{3, 10, 10}, CreatorID: &creator}, // duplicate DM room
		{ID: 200, ParticipantIDs: []int64{1, 2, 3}, CreatorID: &creator},  // group room
		{ID: 300, ParticipantIDs: []int64{1, 999}, CreatorID: &creator},   // only 1 valid user -> skip
	}

	planned, remaps, plannedIDs := PlanLegacyChatRoomMigration(rooms, validUsers)
	require.Len(t, planned, 2)
	assert.True(t, plannedIDs[100])
	assert.True(t, plannedIDs[200])
	assert.False(t, plannedIDs[300])

	assert.Equal(t, int64(100), planned[0].ID)
	assert.Equal(t, "direct", planned[0].Kind)
	require.NotNil(t, planned[0].DirectKey)
	assert.Equal(t, "3:10", *planned[0].DirectKey)
	assert.Equal(t, []int64{3, 10}, planned[0].ParticipantIDs)

	assert.Equal(t, int64(200), planned[1].ID)
	assert.Equal(t, "group", planned[1].Kind)
	assert.Nil(t, planned[1].DirectKey)
	assert.Equal(t, []int64{1, 2, 3}, planned[1].ParticipantIDs)

	assert.Equal(t, int64(100), remaps[105])
	_, has300 := remaps[300]
	assert.False(t, has300)
}

func TestMapLegacyMessageKind(t *testing.T) {
	assert.Equal(t, "text", MapLegacyMessageKind(0))
	assert.Equal(t, "image", MapLegacyMessageKind(1))
	assert.Equal(t, "sticker", MapLegacyMessageKind(2))
	assert.Equal(t, "text", MapLegacyMessageKind(99))
}

func TestMapLegacyChatMemberStatus(t *testing.T) {
	assert.Equal(t, "active", MapLegacyChatMemberStatus(0))
	assert.Equal(t, "left", MapLegacyChatMemberStatus(1))
	assert.Equal(t, "active", MapLegacyChatMemberStatus(99))
}

func TestBuildLegacyMessageMeta(t *testing.T) {
	raw := []byte(`{"url":"https://cdn.obook.vn/1.jpg"}`)
	out := BuildLegacyMessageMeta(raw, 1)

	var parsed map[string]any
	require.NoError(t, json.Unmarshal(out, &parsed))
	assert.Equal(t, "https://cdn.obook.vn/1.jpg", parsed["url"])
	assert.Equal(t, "swap_session", parsed["legacy_chat_type"])

	outNormal := BuildLegacyMessageMeta(nil, 0)
	assert.Equal(t, "{}", string(outNormal))
}
