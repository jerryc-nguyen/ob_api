package contracts

import "encoding/json"

const (
	QueueDefault     = "default"
	QueueRating      = "rating"
	QueueSearchIndex = "search_index"
)

type ReviewRatingChangedArgs struct {
	BookID int64 `json:"book_id"`
}

func (ReviewRatingChangedArgs) Kind() string { return "review.rating_changed" }

type CollectionBookVoteChangedArgs struct {
	CollectionBookID int64 `json:"collection_book_id"`
	VotesCount       int32 `json:"votes_count"`
}

func (CollectionBookVoteChangedArgs) Kind() string { return "collection_book.vote_changed" }

type SearchDocUpsertArgs struct {
	EntityType      string          `json:"entity_type"`
	EntityID        int64           `json:"entity_id"`
	Slug            string          `json:"slug"`
	Title           string          `json:"title"`
	Subtitle        string          `json:"subtitle"`
	Body            string          `json:"body"`
	PopularityScore int32           `json:"popularity_score"`
	Metadata        json.RawMessage `json:"metadata,omitempty"`
}

func (SearchDocUpsertArgs) Kind() string { return "search.doc_upsert" }

type SearchDocDeleteArgs struct {
	EntityType string `json:"entity_type"`
	EntityID   int64  `json:"entity_id"`
}

func (SearchDocDeleteArgs) Kind() string { return "search.doc_delete" }
