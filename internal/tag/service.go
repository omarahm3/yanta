package tag

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/sirupsen/logrus"

	"yanta/internal/document"
	"yanta/internal/events"
	"yanta/internal/logger"
)

type Service struct {
	db       *sql.DB
	store    *Store
	fm       *document.FileManager
	docs     *document.Service
	eventBus *events.EventBus
}

func NewService(
	db *sql.DB,
	store *Store,
	fm *document.FileManager,
	docs *document.Service,
	eventBus *events.EventBus,
) *Service {
	return &Service{
		db:       db,
		store:    store,
		fm:       fm,
		docs:     docs,
		eventBus: eventBus,
	}
}

func (s *Service) emitEvent(eventName string, payload any) {
	if s.eventBus != nil {
		s.eventBus.Emit(eventName, payload)
	}
}

func (s *Service) Create(ctx context.Context, name string) (string, error) {
	tag, err := New(name)
	if err != nil {
		logger.WithError(err).WithField("name", name).Error("failed to validate tag")
		return "", fmt.Errorf("validating tag: %w", err)
	}

	created, err := s.store.Create(ctx, tag)
	if err != nil {
		logger.WithError(err).WithField("name", name).Error("failed to create tag")
		return "", fmt.Errorf("creating tag: %w", err)
	}

	s.emitEvent(events.TagCreated, created)

	logger.WithFields(logrus.Fields{
		"name": created.Name,
	}).Info("tag created")

	return created.Name, nil
}

func (s *Service) GetByName(ctx context.Context, name string) (*Tag, error) {
	normalized := Normalize(name)

	tag, err := s.store.GetByName(ctx, normalized)
	if err != nil {
		logger.WithError(err).WithField("name", normalized).Error("failed to get tag")
		return nil, fmt.Errorf("getting tag: %w", err)
	}

	return tag, nil
}

func (s *Service) ListActive(ctx context.Context) ([]*Tag, error) {
	filters := &GetFilters{
		IncludeDeleted: false,
	}

	tags, err := s.store.Get(ctx, filters)
	if err != nil {
		logger.WithError(err).Error("failed to list active tags")
		return nil, fmt.Errorf("listing active tags: %w", err)
	}

	return tags, nil
}

func (s *Service) SoftDelete(ctx context.Context, name string) error {
	normalized := Normalize(name)

	if err := s.store.SoftDelete(ctx, normalized); err != nil {
		logger.WithError(err).WithField("name", normalized).Error("failed to soft delete tag")
		return fmt.Errorf("soft deleting tag: %w", err)
	}

	s.emitEvent(events.TagDeleted, normalized)

	logger.WithField("name", normalized).Info("tag soft deleted")
	return nil
}

func (s *Service) Restore(ctx context.Context, name string) error {
	normalized := Normalize(name)

	if err := s.store.Restore(ctx, normalized); err != nil {
		logger.WithError(err).WithField("name", normalized).Error("failed to restore tag")
		return fmt.Errorf("restoring tag: %w", err)
	}

	s.emitEvent(events.TagUpdated, normalized)

	logger.WithField("name", normalized).Info("tag restored")
	return nil
}

func (s *Service) Delete(ctx context.Context, name string) error {
	normalized := Normalize(name)

	if err := s.store.HardDelete(ctx, normalized); err != nil {
		logger.WithError(err).WithField("name", normalized).Error("failed to delete tag")
		return fmt.Errorf("deleting tag: %w", err)
	}

	s.emitEvent(events.TagDeleted, normalized)

	logger.WithField("name", normalized).Info("tag deleted")
	return nil
}

// writeTags routes a tag edit through document.Service.Save so it shares the
// save lock, conflict check, watcher self-write note and index rollback with
// editor saves. Save reindexes doc_tag from the file and schedules a git sync.
func (s *Service) writeTags(ctx context.Context, docPath string, edit func([]string) []string) ([]string, error) {
	existing, err := s.fm.ReadFile(docPath)
	if err != nil {
		return nil, fmt.Errorf("reading document file: %w", err)
	}
	tags := normalizeTags(edit(existing.Meta.Tags))
	_, err = s.docs.Save(ctx, document.SaveRequest{
		Path:         docPath,
		ProjectAlias: existing.Meta.Project,
		Title:        existing.Meta.Title,
		Kind:         existing.Kind,
		Blocks:       existing.Blocks,
		Scene:        existing.Scene,
		Assets:       existing.Assets,
		Tags:         tags,
		ExpectedHash: document.ComputeFileHash(existing),
	})
	if err != nil {
		return nil, fmt.Errorf("saving document tags: %w", err)
	}

	s.emitEvent(events.DocumentTagsUpdated, map[string]any{
		"path": docPath,
		"tags": tags,
	})
	return tags, nil
}

func (s *Service) AddTagsToDocument(ctx context.Context, docPath string, tagNames []string) error {
	if docPath == "" {
		return fmt.Errorf("document path is required")
	}

	if len(tagNames) == 0 {
		return fmt.Errorf("at least one tag name is required")
	}

	tags, err := s.writeTags(ctx, docPath, func(current []string) []string {
		return append(current, tagNames...)
	})
	if err != nil {
		logger.WithError(err).WithFields(logrus.Fields{
			"docPath": docPath,
			"tags":    tagNames,
		}).Error("failed to add tags to document")
		return err
	}

	logger.WithFields(logrus.Fields{
		"docPath": docPath,
		"tags":    tags,
	}).Info("tags added to document")
	return nil
}

func (s *Service) RemoveTagsFromDocument(
	ctx context.Context,
	docPath string,
	tagNames []string,
) error {
	if docPath == "" {
		return fmt.Errorf("document path is required")
	}

	if len(tagNames) == 0 {
		return fmt.Errorf("at least one tag name is required")
	}

	toRemove := make(map[string]bool)
	for _, tag := range normalizeTags(tagNames) {
		toRemove[tag] = true
	}

	tags, err := s.writeTags(ctx, docPath, func(current []string) []string {
		filtered := make([]string, 0, len(current))
		for _, tag := range current {
			if !toRemove[tag] {
				filtered = append(filtered, tag)
			}
		}
		return filtered
	})
	if err != nil {
		logger.WithError(err).WithFields(logrus.Fields{
			"docPath": docPath,
			"tags":    tagNames,
		}).Error("failed to remove tags from document")
		return err
	}

	logger.WithFields(logrus.Fields{
		"docPath": docPath,
		"tags":    tags,
	}).Info("tags removed from document")
	return nil
}

func (s *Service) RemoveAllDocumentTags(ctx context.Context, docPath string) error {
	if docPath == "" {
		return fmt.Errorf("document path is required")
	}

	if _, err := s.writeTags(ctx, docPath, func([]string) []string { return []string{} }); err != nil {
		logger.WithError(err).WithField("docPath", docPath).Error("failed to remove all tags from document")
		return err
	}

	logger.WithField("docPath", docPath).Info("all tags removed from document")
	return nil
}

func (s *Service) GetDocumentTags(ctx context.Context, docPath string) ([]string, error) {
	if docPath == "" {
		return nil, fmt.Errorf("document path is required")
	}

	tags, err := s.store.GetDocumentTags(ctx, docPath)
	if err != nil {
		logger.WithError(err).WithField("docPath", docPath).Error("failed to get document tags")
		return nil, fmt.Errorf("getting document tags: %w", err)
	}

	tagNames := make([]string, len(tags))
	for i, tag := range tags {
		tagNames[i] = tag.Name
	}

	return tagNames, nil
}
