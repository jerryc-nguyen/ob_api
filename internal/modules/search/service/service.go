package service

import (
	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/store/gen"
)

type Service struct {
	queries    gen.Querier
	bookReader contracts.BookReader
	userReader contracts.UserReader
}

func New(queries gen.Querier, bookReader contracts.BookReader, userReader contracts.UserReader) *Service {
	return &Service{
		queries:    queries,
		bookReader: bookReader,
		userReader: userReader,
	}
}
