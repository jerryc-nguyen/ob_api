package bookmark

type BookmarkRequest struct {
	BookID    int64  `json:"book_id" binding:"required,gt=0"`
	ShelfSlug string `json:"shelf_slug" binding:"required"`
}

type BookmarkDTO struct {
	Saved      bool  `json:"saved"`
	BooksCount int32 `json:"books_count"`
}
