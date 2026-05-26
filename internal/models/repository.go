package models

import "time"

type Repository struct {
	BaseModel
	Name        string     `gorm:"not null" json:"name"`
	Path        string     `gorm:"uniqueIndex;not null" json:"path"`
	URL         string     `json:"url"`
	Branch      string     `gorm:"default:'main'" json:"branch"`
	Language    string     `json:"language"`
	Status      string     `gorm:"default:'pending'" json:"status"`
	Stats       string     `json:"stats" gorm:"type:text"`
	LastIndexed *time.Time `json:"last_indexed"`
}

type RepoStats struct {
	SymbolCount int `json:"symbol_count"`
	EdgeCount   int `json:"edge_count"`
	FileCount   int `json:"file_count"`
}
