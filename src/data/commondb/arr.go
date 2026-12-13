package commondb

import (
	"fmt"

	rsql "github.com/sebastiw/go-rsql-mysql"
	"github.com/sebastiw/sidan-backend/src/models"
)

func (d *CommonDatabase) CreateArr(arr *models.Arr) (*models.Arr, error) {
	result := d.DB.Create(arr)
	if result.Error != nil {
		return nil, result.Error
	}
	return arr, nil
}

func (d *CommonDatabase) ReadArr(id int64) (*models.Arr, error) {
	var arr models.Arr
	result := d.DB.First(&arr, id)
	if result.Error != nil {
		return nil, result.Error
	}
	return &arr, nil
}

// RSQL configuration for arr filtering
var arrAllowedKeys = []string{
	"cl2015_arrsidan.id",
	"cl2015_arrsidan.namn",
	"cl2015_arrsidan.start_date",
	"cl2015_arrsidan.plats",
	"cl2015_arrsidan.organisator",
}

func (d *CommonDatabase) ReadArrs(take int, skip int, rsqlFilter string) ([]models.Arr, error) {
	var arrs []models.Arr

	// Start with base query
	query := d.DB.Model(&models.Arr{})

	// If RSQL filtering requested, parse and apply
	if rsqlFilter != "" {
		// Create parser with key transformer
		parser, err := rsql.NewParser(
			rsql.MySQL(),
			rsql.WithKeyTransformers(func(key string) string {
				// Prefix fields with table name, matching arrAllowedKeys
				return "cl2015_arrsidan." + key
			}),
		)
		if err != nil {
			return nil, fmt.Errorf("RSQL parser creation failed: %w", err)
		}

		// Parse RSQL query string to SQL
		sqlCondition, err := parser.Process(rsqlFilter, rsql.SetAllowedKeys(arrAllowedKeys))
		if err != nil {
			return nil, fmt.Errorf("RSQL parse error: %w", err)
		}

		query = query.Where(sqlCondition)
	}

	// Execute query with ordering and pagination
	result := query.
		Order("cl2015_arrsidan.id DESC").
		Limit(take).
		Offset(skip).
		Find(&arrs)

	if result.Error != nil {
		return nil, result.Error
	}
	return arrs, nil
}

func (d *CommonDatabase) UpdateArr(arr *models.Arr) (*models.Arr, error) {
	result := d.DB.Model(arr).Updates(arr)
	if result.Error != nil {
		return nil, result.Error
	}
	return arr, nil
}

func (d *CommonDatabase) DeleteArr(arr *models.Arr) (*models.Arr, error) {
	result := d.DB.Delete(arr)
	if result.Error != nil {
		return nil, result.Error
	}
	return arr, nil
}
