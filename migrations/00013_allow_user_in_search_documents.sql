-- +goose Up
ALTER TABLE search_documents
    DROP CONSTRAINT IF EXISTS search_documents_entity_type_check;

ALTER TABLE search_documents
    ADD CONSTRAINT search_documents_entity_type_check
    CHECK (entity_type IN ('book', 'collection', 'user'));

-- +goose Down
DELETE FROM search_documents WHERE entity_type = 'user';

ALTER TABLE search_documents
    DROP CONSTRAINT IF EXISTS search_documents_entity_type_check;

ALTER TABLE search_documents
    ADD CONSTRAINT search_documents_entity_type_check
    CHECK (entity_type IN ('book', 'collection'));
