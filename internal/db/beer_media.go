package db

import (
	"context"
	"fmt"
	"log/slog"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/my-pet-projects/collection/internal/model"
)

type BeerMediaStore struct {
	db     *DbClient
	logger *slog.Logger
}

func NewBeerMediaStore(db *DbClient, logger *slog.Logger) BeerMediaStore {
	return BeerMediaStore{
		db:     db,
		logger: logger,
	}
}

func (s BeerMediaStore) UpsertBeerMediaItem(ctx context.Context, mediaItem model.MediaItem, mediaImg *model.MediaImage, beerID *int) (model.BeerMedia, error) {
	itemToUpsert := model.BeerMedia{
		MediaID: mediaItem.ID,
		Type:    mediaImg.ImageType,
		BeerID:  beerID,
	}
	res := s.db.gorm.
		Debug().
		Clauses(
			clause.OnConflict{
				DoNothing: true,
			},
		).
		// Table("beer_medias").
		Create(&itemToUpsert)

	return itemToUpsert, res.Error
}

func (s BeerMediaStore) FetchMediaItems(ctx context.Context, filter model.MediaItemsFilter) ([]model.BeerMedia, error) {
	var items []model.BeerMedia

	query := s.db.gorm.Debug()

	if filter.IncludeAll {
		result := query.Joins("Media").Find(&items)
		return items, result.Error
	}

	result := s.db.gorm.
		Where(model.BeerMedia{BeerID: &filter.BeerID}).
		Or(model.BeerMedia{ID: filter.ID}).
		Or("beer_id IS NULL").
		Joins("Media").
		Find(&items)

	return items, result.Error
}

func (s BeerMediaStore) FetchOccupiedSlotIDs(ctx context.Context, geoPrefix string) ([]string, error) {
	var slotIDs []string

	result := s.db.gorm.
		WithContext(ctx).
		Debug().
		Model(&model.BeerMedia{}).
		Where("slot_id IS NOT NULL").
		Where("slot_id != ''").
		Where("slot_id LIKE ?", geoPrefix+"-%").
		Pluck("slot_id", &slotIDs)

	return slotIDs, result.Error
}

func (s BeerMediaStore) SimilarMediaItems(ctx context.Context, item model.BeerMedia) ([]model.BeerMedia, error) {
	var items []model.BeerMedia
	result := s.db.gorm.
		Debug().
		Where("Hash = @hash", map[string]any{"hash": item.Media.Hash}).
		Joins("Media").
		Find(&items)

	return items, result.Error
}

func (s BeerMediaStore) UpdateMediaItems(ctx context.Context, items []model.BeerMedia) error {
	res := s.db.gorm.
		Debug().
		Save(&items)

	return res.Error
}

func (s BeerMediaStore) DeleteBeerMedia(ctx context.Context, item model.BeerMedia) (bool, error) {
	mediaItemDeleted := false
	err := s.db.gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.
			Debug().
			Delete(&model.BeerMedia{ID: item.ID})
		if res.Error != nil {
			return res.Error
		}

		var references int64
		res = tx.
			Model(&model.BeerMedia{}).
			Where("media_id = ?", item.MediaID).
			Count(&references)
		if res.Error != nil {
			return res.Error
		}
		if references > 0 {
			return nil
		}

		res = tx.
			Debug().
			Delete(&model.MediaItem{ID: item.MediaID})
		if res.Error != nil {
			return res.Error
		}
		mediaItemDeleted = true
		return nil
	})
	if err != nil {
		return mediaItemDeleted, fmt.Errorf("delete beer media: %w", err)
	}

	return mediaItemDeleted, nil
}

// FetchCapMediaWithoutHash returns all crown cap BeerMedia records where the perceptual hash is empty.
func (s BeerMediaStore) FetchCapMediaWithoutHash(ctx context.Context) ([]model.BeerMedia, error) {
	var items []model.BeerMedia
	result := s.db.gorm.
		WithContext(ctx).
		Debug().
		Joins("Media").
		Where("beer_medias.type = ?", model.BeerMediaCrownCap).
		Where("Media.perceptual_hash IS NULL OR Media.perceptual_hash = ''").
		Find(&items)

	return items, result.Error
}

// FetchCapMediaWithHash returns all crown cap BeerMedia records that have perceptual hashes.
func (s BeerMediaStore) FetchCapMediaWithHash(ctx context.Context) ([]model.BeerMedia, error) {
	var items []model.BeerMedia
	result := s.db.gorm.
		WithContext(ctx).
		Debug().
		Joins("Media").
		Where("beer_medias.type = ?", model.BeerMediaCrownCap).
		Where("Media.perceptual_hash IS NOT NULL AND Media.perceptual_hash != ''").
		Find(&items)

	return items, result.Error
}

// FetchAllCapMedia returns all crown cap BeerMedia records regardless of hash status.
func (s BeerMediaStore) FetchAllCapMedia(ctx context.Context) ([]model.BeerMedia, error) {
	var items []model.BeerMedia
	result := s.db.gorm.
		WithContext(ctx).
		Debug().
		Joins("Media").
		Where("beer_medias.type = ?", model.BeerMediaCrownCap).
		Find(&items)

	return items, result.Error
}

// UpdateMediaItemHash stores the perceptual hash for a media item.
func (s BeerMediaStore) UpdateMediaItemHash(ctx context.Context, mediaItemID int, hash string) error {
	res := s.db.gorm.
		WithContext(ctx).
		Debug().
		Model(&model.MediaItem{}).
		Where("id = ?", mediaItemID).
		Update("perceptual_hash", hash)

	return res.Error
}

// ResetAllCapHashes clears perceptual hashes for all crown cap media items.
func (s BeerMediaStore) ResetAllCapHashes(ctx context.Context) (int64, error) {
	subquery := s.db.gorm.
		Model(&model.BeerMedia{}).
		Select("media_id").
		Where("type = ?", model.BeerMediaCrownCap)

	res := s.db.gorm.
		WithContext(ctx).
		Debug().
		Model(&model.MediaItem{}).
		Where("id IN (?)", subquery).
		Update("perceptual_hash", "")

	return res.RowsAffected, res.Error
}
